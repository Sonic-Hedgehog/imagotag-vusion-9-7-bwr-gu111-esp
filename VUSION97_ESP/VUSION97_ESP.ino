#include <HTTPClient.h>
#include <LittleFS.h>
#include <Preferences.h>
#include <WebServer.h>
#include <WiFi.h>
#include <WiFiUdp.h>
#include <esp_mac.h>
#include <esp_netif.h>
#include <esp_netif_net_stack.h>
#include <esp_sleep.h>
#include <esp_system.h>
#include <esp_task_wdt.h>
#include <lwip/etharp.h>
#include <time.h>
#include "StatusScreen.h"

constexpr uint8_t batteryPin = 34;
constexpr uint16_t discoveryPort = 37020;
constexpr uint32_t setupDurationMs = 120000;
constexpr unsigned defaultCheckMinutes = 1;
constexpr unsigned recoveryCheckMinutes = 240;
constexpr unsigned offlineAfterMisses = 5;
constexpr char defaultVAP[] = "192.168.10.152";
constexpr char iotVAP[] = "10.42.43.152";
constexpr char legacyVAP[] = "192.168.10.152:8081";
constexpr char discoveryRequest[] = "OEPL-VAP DISCOVER 1";
constexpr char discoveryReply[] = "OEPL-VAP HERE 1 ";
constexpr const char* cachePaths[] = {"/frame-a.bin", "/frame-b.bin"};

struct SetupPage
{
  TaskHandle_t caller;
  const char* reason;
};

enum class SetupResult { Unavailable, TimedOut, Saved };

Preferences settings;
char setupSSID[24];
StatusInfo device;
bool cacheReady = false;
bool watchingWakeCycle = false;

void startWakeWatchdog()
{
  esp_task_wdt_config_t config{};
  config.timeout_ms = 150000;
#if CONFIG_ESP_TASK_WDT_CHECK_IDLE_TASK_CPU0
  config.idle_core_mask |= 1U;
#endif
#if CONFIG_ESP_TASK_WDT_CHECK_IDLE_TASK_CPU1
  config.idle_core_mask |= 2U;
#endif
  config.trigger_panic = true;
  esp_err_t result = esp_task_wdt_init(&config);
  if (result == ESP_ERR_INVALID_STATE) result = esp_task_wdt_reconfigure(&config);
  watchingWakeCycle = result == ESP_OK && esp_task_wdt_add(nullptr) == ESP_OK;
  if (!watchingWakeCycle) Serial.println("Watchdog konnte nicht gestartet werden.");
}

void addMeasurement()
{
  pinMode(batteryPin, INPUT);
  analogSetPinAttenuation(batteryPin, ADC_11db);
  analogReadMilliVolts(batteryPin);
  uint32_t total = 0;
  for (unsigned sample = 0; sample < 16; ++sample)
  {
    total += analogReadMilliVolts(batteryPin);
    delay(2);
  }
  const int cells = settings.getUChar("cells", 0);
  device.batteryAdcMv = total / 16;
  const int measuredMv = device.batteryAdcMv * 1330 / 330;
  Serial.printf("Batterie GPIO%u: ADC %u mV, berechnet %d mV\n", batteryPin, device.batteryAdcMv, measuredMv);
  const int minimumCells = cells ? cells : 1;
  const int maximumCells = cells ? cells : 2;
  if (measuredMv < minimumCells * 1700 || measuredMv > maximumCells * 3400) return;
  device.millivolts = measuredMv;
  const int empty = settings.getUShort("emptyMv", 2400);
  const int full = settings.getUShort("fullMv", 3100);
  if (cells && full > empty)
    device.percent = constrain((device.millivolts / cells - empty) * 100 / (full - empty), 0, 100);
}

String contactTime(uint32_t epoch)
{
  if (epoch < 1600000000) return "";
  char text[20];
  const time_t timestamp = epoch;
  struct tm local;
  localtime_r(&timestamp, &local);
  strftime(text, sizeof(text), "%d.%m.%Y %H:%M", &local);
  return text;
}

void drawSetup(void* context)
{
  const auto& page = *static_cast<SetupPage*>(context);
  const bool shown = showStatus(device, "", page.reason, setupSSID);
  Serial.printf("Einrichtungsseite: %s\n", shown ? "OK" : "Fehler");
  xTaskNotifyGive(page.caller);
  vTaskDelete(nullptr);
}

SetupResult configureWiFi(const char* reason)
{
  const uint32_t id = static_cast<uint32_t>(ESP.getEfuseMac() >> 24) & 0xFFFFFF;
  snprintf(setupSSID, sizeof(setupSSID), "VUSION97-%06lX", static_cast<unsigned long>(id));
  WiFi.mode(WIFI_AP);
  if (!WiFi.softAP(setupSSID))
  {
    Serial.println("Einrichtungs-WLAN konnte nicht gestartet werden.");
    WiFi.mode(WIFI_OFF);
    return SetupResult::Unavailable;
  }

  WebServer portal(80);
  bool saved = false;
  portal.on("/", HTTP_GET, [&]() {
    portal.send(200, "text/html; charset=utf-8", String(
      "<!doctype html><html lang=de><meta charset=utf-8>"
      "<meta name=viewport content='width=device-width,initial-scale=1'>"
      "<title>") + tagName + "</title><h1>" + tagName + "</h1><h2>WLAN einrichten</h2><p>" + reason + "</p>"
      "<form action=/save method=post>"
      "<p><label>WLAN-Name <input name=ssid maxlength=32 required></label></p>"
      "<p><label>Schluessel des Heim-WLANs (falls geschuetzt) <input name=password type=password maxlength=63></label></p>"
      "<p><label>VAP-Adresse (optional) <input name=vap maxlength=96 placeholder='IP-Adresse oder Hostname'></label></p>"
      "<p><label>Abfrageintervall in Minuten <input name=minutes type=number min=1 max=720 value=1 required></label></p>"
      "<p><label>3-V-Knopfzellen in Serie (CR2032/CR2450) <select name=cells><option value=0>Unbekannt / % deaktiviert</option>"
      "<option value=1>Eine / Parallelschaltung</option><option value=2>Zwei in Serie</option></select></label></p>"
      "<p><label>Leergrenze pro Zelle in mV <input name=empty type=number min=2000 max=3000 value=2400 required></label></p>"
      "<p><label>Vollspannung pro Zelle in mV <input name=full type=number min=2500 max=3300 value=3100 required></label></p>"
      "<button>Speichern</button></form></html>");
  });
  portal.on("/save", HTTP_POST, [&]() {
    const String ssid = portal.arg("ssid");
    const String password = portal.arg("password");
    const String vap = portal.arg("vap");
    const long minutes = portal.arg("minutes").toInt();
    const long cells = portal.arg("cells").toInt();
    const long empty = portal.arg("empty").toInt();
    const long full = portal.arg("full").toInt();
    if (ssid.isEmpty() || ssid.length() > 32 || password.length() > 63 ||
        (password.length() != 0 && password.length() < 8) || vap.length() > 96 ||
        vap.indexOf('/') >= 0 || vap.indexOf(' ') >= 0 || vap.indexOf('\r') >= 0 || vap.indexOf('\n') >= 0 ||
        minutes < 1 || minutes > 720 || cells < 0 || cells > 2 ||
        empty < 2000 || empty > 3000 || full < 2500 || full > 3300 || full <= empty)
    {
      portal.send(400, "text/plain", "Ungueltige Angaben.");
      return;
    }
    if (settings.getString("ssid", "") != ssid || settings.getString("vap", "") != vap)
      settings.remove("lastVAP");
    settings.putString("password", password);
    settings.putString("vap", vap);
    settings.putUShort("pollMinutes", minutes);
    settings.putUChar("cells", cells);
    settings.putUShort("emptyMv", empty);
    settings.putUShort("fullMv", full);
    settings.putString("ssid", ssid);
    portal.send(200, "text/plain", "Gespeichert. Das Display sucht jetzt den VAP.");
    saved = true;
  });

  settings.remove("screen");
  portal.begin();
  const uint32_t start = millis();
  SetupPage page{xTaskGetCurrentTaskHandle(), reason};
  const bool started = xTaskCreate(drawSetup, "epaper-setup", 6144,
                                   &page, 1, nullptr) == pdPASS;
  Serial.printf("%s. Offenes Einrichtungs-WLAN: %s (120 Sekunden), http://192.168.4.1\n", reason, setupSSID);
  while (!saved && millis() - start < setupDurationMs)
  {
    portal.handleClient();
    if (watchingWakeCycle) esp_task_wdt_reset();
    delay(15);
  }
  if (saved) delay(300);
  portal.stop();
  WiFi.softAPdisconnect(true);
  WiFi.mode(WIFI_OFF);
  if (started && !ulTaskNotifyTake(pdTRUE, pdMS_TO_TICKS(130000)))
  {
    Serial.println("Panel-Setup abgebrochen: Neustart.");
    pinMode(powerPin, INPUT);
    Serial.flush();
    esp_restart();
  }
  if (watchingWakeCycle) esp_task_wdt_reset();
  return saved ? SetupResult::Saved : SetupResult::TimedOut;
}

bool connectWiFi(const String& ssid)
{
  WiFi.mode(WIFI_STA);
  WiFi.setSleep(false);
  WiFi.begin(ssid.c_str(), settings.getString("password", "").c_str());
  const uint32_t start = millis();
  while (WiFi.status() != WL_CONNECTED && millis() - start < 8500) delay(100);
  if (WiFi.status() != WL_CONNECTED)
  {
    Serial.printf("WLAN-Verbindung fehlgeschlagen, Status %d.\n", WiFi.status());
    WiFi.mode(WIFI_OFF);
    return false;
  }
  device.wifi = WiFi.SSID();
  device.ip = WiFi.localIP().toString();
  Serial.printf("WLAN verbunden: %s\n", device.ip.c_str());
  if (settings.getString("lastIP", "") != device.ip) settings.putString("lastIP", device.ip);
  return true;
}
String discoverVAP()
{
  WiFiUDP udp;
  if (!udp.begin(0)) return "";
  const IPAddress ip = WiFi.localIP();
  const IPAddress mask = WiFi.subnetMask();
  IPAddress broadcast;
  for (int i = 0; i < 4; ++i) broadcast[i] = ip[i] | uint8_t(~mask[i]);
  for (unsigned attempt = 0; attempt < 3; ++attempt)
  {
    if (udp.beginPacket(broadcast, discoveryPort))
    {
      udp.write(reinterpret_cast<const uint8_t*>(discoveryRequest), sizeof(discoveryRequest) - 1);
      udp.endPacket();
    }
    const uint32_t sent = millis();
    while (millis() - sent < 350)
    {
      if (udp.parsePacket())
      {
        char reply[48];
        const int size = udp.read(reply, sizeof(reply) - 1);
        if (size > 0)
        {
          reply[size] = '\0';
          if (strncmp(reply, discoveryReply, sizeof(discoveryReply) - 1) == 0)
          {
            char* end = nullptr;
            const long port = strtol(reply + sizeof(discoveryReply) - 1, &end, 10);
            if (*end == '\0' && port > 0 && port <= 65535)
            {
              const String host = udp.remoteIP().toString();
              return port == 80 ? host : host + ":" + String(port);
            }
          }
        }
      }
      delay(15);
    }
  }
  return "";
}


bool storeFrame(HTTPClient& http, const String& etag)
{
  if (!cacheReady || http.getSize() != 4 * planeBytes || etag.length() != 34) return false;
  const String previous = settings.getString("cache", "");
  const unsigned slot = previous.startsWith("0") ? 1 : 0;
  File file = LittleFS.open(cachePaths[slot], FILE_WRITE);
  if (!file) return false;
  const int downloaded = http.writeToStream(&file);
  file.close();
  if (downloaded != 4 * planeBytes)
  {
    LittleFS.remove(cachePaths[slot]);
    return false;
  }
  return settings.putString("cache", String(slot) + etag) != 0;
}

struct LocalVAP
{
  struct netif* station;
  ip4_addr_t address;
  bool announce;
  bool request;
};

esp_err_t probeLocalVAP(void* context)
{
  auto& peer = *static_cast<LocalVAP*>(context);
  if (peer.announce) etharp_gratuitous(peer.station);
  struct eth_addr* mac;
  const ip4_addr_t* address;
  if (etharp_find_addr(peer.station, &peer.address, &mac, &address) >= 0) return ESP_OK;
  if (peer.request) etharp_query(peer.station, &peer.address, nullptr);
  return ESP_ERR_NOT_FOUND;
}

void resolveLocalVAP(const String& server)
{
  const int portSeparator = server.indexOf(':');
  IPAddress address;
  if (!address.fromString(portSeparator < 0 ? server : server.substring(0, portSeparator))) return;
  const uint32_t mask = WiFi.subnetMask();
  if ((static_cast<uint32_t>(address) & mask) != (static_cast<uint32_t>(WiFi.localIP()) & mask)) return;

  esp_netif_t* wifi = esp_netif_get_handle_from_ifkey("WIFI_STA_DEF");
  if (!wifi) return;
  LocalVAP peer{static_cast<struct netif*>(esp_netif_get_netif_impl(wifi)), {}, true, true};
  if (!peer.station) return;
  IP4_ADDR(&peer.address, address[0], address[1], address[2], address[3]);
  for (unsigned attempt = 0; attempt < 6; ++attempt)
  {
    peer.announce = attempt == 0;
    peer.request = attempt == 0 || attempt == 3;
    if (esp_netif_tcpip_exec(probeLocalVAP, &peer) == ESP_OK) return;
    delay(125);
  }
  Serial.printf("VAP: noch keine ARP-Antwort fuer %s\n", address.toString().c_str());
}

unsigned checkMinutes()
{
  const unsigned minutes = settings.getUShort("pollMinutes", defaultCheckMinutes);
  return device.percent >= 0 && device.percent < 15 ? max(minutes, recoveryCheckMinutes) : minutes;
}

bool validChipTemperature(float temperature)
{
  // The classic ESP32 can return ROM value 128 (53.33 C) when no measurement is available.
  return temperature >= -40 && temperature <= 125 && fabsf(temperature - 53.33333f) > 0.05f;
}

int checkVAP(float wakeTemperature)
{
  const uint32_t mask = WiFi.subnetMask();
  const uint32_t network = static_cast<uint32_t>(WiFi.localIP()) & mask;
  IPAddress iotAddress;
  iotAddress.fromString(iotVAP);
  const bool onIoT = mask != 0 && network == (static_cast<uint32_t>(iotAddress) & mask);
  const char* fallback = onIoT ? iotVAP : defaultVAP;
  String server = settings.getString("vap", "");
  const String remembered = settings.getString("lastVAP", "");
  if (server.isEmpty()) server = remembered.isEmpty() ? discoverVAP() : remembered;
  if (server.isEmpty() || (onIoT && server == defaultVAP)) server = fallback;

  const bool timerWake = esp_sleep_get_wakeup_cause() == ESP_SLEEP_WAKEUP_TIMER;
  const bool wakeTemperatureValid = validChipTemperature(wakeTemperature);
  float chipTemperature = wakeTemperature;
  if (!timerWake || !wakeTemperatureValid)
  {
    const float wifiTemperature = temperatureRead();
    Serial.printf("ESP32-Temperatur nach WLAN-Start: %.1f C%s\n", wifiTemperature,
                  validChipTemperature(wifiTemperature) ? "" : " (ungueltig)");
    if (!wakeTemperatureValid) chipTemperature = wifiTemperature;
  }
  const bool temperatureValid = validChipTemperature(chipTemperature);
  const auto resetReason = esp_reset_reason();
  int wakeReason = 1; // OEPL BOOT
  if (timerWake) wakeReason = 0;
  else if (resetReason == ESP_RST_WDT || resetReason == ESP_RST_TASK_WDT || resetReason == ESP_RST_INT_WDT)
    wakeReason = 254;
  const String telemetry = "&pollSeconds=" + String(checkMinutes() * 60) + "&wakeReason=" + String(wakeReason) +
                           (temperatureValid ? "&temperatureC=" + String(chipTemperature, 1) : String());
  for (unsigned attempt = 0; attempt < 3; ++attempt)
  {
    resolveLocalVAP(server);
    HTTPClient http;
    http.setReuse(false);
    http.setConnectTimeout(3500);
    http.setTimeout(6500);
    const String url = "http://" + server + "/device/frame?batteryMv=" + String(device.millivolts) +
                       "&batteryPct=" + String(device.percent) + "&batteryAdcMv=" + String(device.batteryAdcMv) +
                       "&rssi=" + String(WiFi.RSSI()) + telemetry;
    if (http.begin(url))
    {
      const char* headers[] = {"ETag", "X-OEPL-VAP", "X-OEPL-Time"};
      http.collectHeaders(headers, 3);
      http.addHeader("X-VUSION-MAC", device.wifiMAC);
      http.addHeader("X-VUSION-IP", device.ip);
      http.addHeader("X-VUSION-Name", tagName);
      const String shown = settings.getString("etag", "");
      if (!shown.isEmpty()) http.addHeader("If-None-Match", shown);
      const int status = http.GET();
      const bool identified = http.header("X-OEPL-VAP") == "1";
      const uint32_t epoch = strtoul(http.header("X-OEPL-Time").c_str(), nullptr, 10);
      const bool reached = identified && (status == HTTP_CODE_NO_CONTENT ||
          status == HTTP_CODE_NOT_MODIFIED || status == HTTP_CODE_OK);
      if (reached && status == HTTP_CODE_OK && !storeFrame(http, http.header("ETag")))
        Serial.println("VAP: Bilduebertragung wird beim naechsten Check-in wiederholt.");
      http.end();
      if (reached)
      {
        device.offline = false;
        device.vap = server;
        if (epoch >= 1600000000)
        {
          settings.putUInt("lastContact", epoch);
          device.lastSeen = contactTime(epoch);
        }
        if (remembered != server) settings.putString("lastVAP", server);
        Serial.printf("VAP: %s HTTP %d, Batterie %d mV\n", server.c_str(), status, device.millivolts);
        if (temperatureValid) Serial.printf("ESP32-Temperatur gemeldet: %.1f C (%s WLAN-Start)\n",
                                           chipTemperature, wakeTemperatureValid ? "vor" : "nach");
        return status;
      }
      Serial.printf("VAP: HTTP %d (%s) bei %s\n", status, HTTPClient::errorToString(status).c_str(), server.c_str());
      if (status < 0 && attempt == 0 && server == fallback) continue;
    }
    if (attempt == 0 && server != fallback)
    {
      server = fallback;
      continue;
    }
    const String discovered = discoverVAP();
    if (discovered.isEmpty() || discovered == server || discovered == remembered) break;
    server = discovered;
  }
  return -1;
}

bool showCachedImage(const String& cache, const String& screenKey)
{
  const unsigned slot = cache[0] - '0';
  File file = LittleFS.open(cachePaths[slot], FILE_READ);
  if (!file || file.size() != 4 * planeBytes) return false;
  const bool updated = showImage(file, device);
  file.close();

  if (!updated) return false;
  settings.putString("etag", cache.substring(1));
  settings.putString("screen", screenKey);
  Serial.println("VAP-Bild angezeigt.");
  return true;
}

void renderIdle(bool wifiConnected, bool keepSetup)
{
  if (keepSetup) return;
  const String cache = settings.getString("cache", "");
  const bool image = cacheReady && cache.length() == 35 && (cache[0] == '0' || cache[0] == '1') &&
                     LittleFS.exists(cachePaths[cache[0] - '0']);
  // Round a healthy estimate to 5% to avoid a full refresh for minor battery drift.
  if (device.percent >= 15) device.percent -= device.percent % 5;
  const int batteryBadge = device.percent >= 0 ? device.percent : (device.millivolts ? device.millivolts / 50 * 50 : 0);
  if (device.percent < 0) device.millivolts = batteryBadge;
  const String indicators = ":" + String(batteryBadge) + ":" + String(device.offline ? 1 : 0) + ":" + firmwareVersion;
  const String current = settings.getString("screen", "");
  if (image)
  {
    const String imageKey = "image:" + cache + indicators;
    if (current == imageKey || showCachedImage(cache, imageKey)) return;
    Serial.println("Bild-Cache oder Display-Refresh fehlgeschlagen.");
    if (settings.isKey("etag")) settings.remove("etag");
    return;
  }
  const String key = String(wifiConnected ? (device.offline ? "vap-fail" : "ready") : "wifi-fail") +
                     indicators + ":" + device.ip + ":" + device.vap + ":" + device.wifi;
  if (current != key)
  {
    const bool shown = !wifiConnected
      ? showStatus(device, "Kein WLAN", "Setup: ESP32 neu starten.")
      : device.offline
        ? showStatus(device, "Kein VAP gefunden", "LAN-Adresse und Docker pruefen.")
        : showStatus(device, "VAP verbunden", "Warte auf einen Bildauftrag.");
    if (shown) settings.putString("screen", key);
  }
}

void setup()
{
  pinMode(powerPin, INPUT);
  Serial.begin(115200);
  Serial.printf("%s / Firmware %s\n", tagName, firmwareVersion);
  Serial.printf("Start: Resetursache %d, Weckursache %d\n", esp_reset_reason(), esp_sleep_get_wakeup_cause());
  startWakeWatchdog();
  setCpuFrequencyMhz(80);
  const float wakeTemperature = temperatureRead();
  Serial.printf("ESP32-Temperatur vor WLAN-Start: %.1f C%s\n", wakeTemperature,
                validChipTemperature(wakeTemperature) ? "" : " (ungueltig)");
  setenv("TZ", "CET-1CEST,M3.5.0,M10.5.0/3", 1);
  tzset();
  WiFi.persistent(false);
  // Keep the original NVS namespace so upgrades retain credentials and the image cache index.
  settings.begin("lidl97-vap", false);
  for (const char* key : {"vap", "lastVAP"})
  {
    if (settings.getString(key, "") == legacyVAP) settings.putString(key, defaultVAP);
  }
  if (!settings.isKey("pollMinutes") && settings.isKey("minutes"))
  {
    const unsigned previousMinutes = settings.getUShort("minutes", recoveryCheckMinutes);
    settings.putUShort("pollMinutes", previousMinutes == recoveryCheckMinutes ? defaultCheckMinutes : previousMinutes);
  }
  cacheReady = LittleFS.begin(true);
  addMeasurement();
  uint8_t mac[6];
  esp_read_mac(mac, ESP_MAC_WIFI_STA);
  char address[18];
  snprintf(address, sizeof(address), "%02X:%02X:%02X:%02X:%02X:%02X",
           mac[0], mac[1], mac[2], mac[3], mac[4], mac[5]);
  device.wifiMAC = address;
  device.wifi = settings.getString("ssid", "--");
  device.ip = settings.getString("lastIP", "--");
  device.vap = settings.getString("lastVAP", "--");
  const uint32_t lastContact = settings.getUInt("lastContact", 0);
  device.lastSeen = contactTime(lastContact);

  const bool timerWake = esp_sleep_get_wakeup_cause() == ESP_SLEEP_WAKEUP_TIMER;
  String ssid = settings.getString("ssid", "");
  bool connected = !ssid.isEmpty() && connectWiFi(ssid);
  bool reached = connected && checkVAP(wakeTemperature) > 0;
  bool keepSetup = false;
  const bool setupOffered = settings.getBool("setupOffered", false);
  if (!reached && (!timerWake || (!connected && !setupOffered)))
  {
    if (!setupOffered) settings.putBool("setupOffered", true);
    const char* reason = connected ? "VAP nicht erreichbar" : "WLAN nicht erreichbar";
    if (ssid.isEmpty()) reason = "WLAN noch nicht eingerichtet";
    const SetupResult setup = configureWiFi(reason);
    if (setup == SetupResult::Saved)
    {
      ssid = settings.getString("ssid", "");
      connected = !ssid.isEmpty() && connectWiFi(ssid);
      reached = connected && checkVAP(wakeTemperature) > 0;
    }
    keepSetup = setup == SetupResult::TimedOut;
  }

  if (connected && settings.getBool("setupOffered", false)) settings.remove("setupOffered");
  const unsigned previousMisses = settings.getUChar("missedPolls", 0);
  const unsigned misses = reached ? 0 : min(offlineAfterMisses, previousMisses + 1);
  if (misses != previousMisses) settings.putUChar("missedPolls", misses);
  device.offline = misses >= offlineAfterMisses;
  if (misses) Serial.printf("VAP: %u/%u Abfragezyklen ohne Kontakt.\n", misses, offlineAfterMisses);
  WiFi.mode(WIFI_OFF);
  Serial.printf("Aktiv bis WLAN aus: %lu ms\n", millis());
  if (watchingWakeCycle) esp_task_wdt_reset();
  renderIdle(connected, keepSetup);

  const unsigned minutes = checkMinutes();
  unsigned long sleepMs = 0;
  if (!ssid.isEmpty())
  {
    const unsigned long periodMs = minutes * 60000UL;
    const unsigned long awakeMs = millis();
    sleepMs = periodMs > awakeMs ? max(periodMs - awakeMs, 1000UL) : 1000UL;
    esp_sleep_enable_timer_wakeup(static_cast<uint64_t>(sleepMs) * 1000ULL);
  }
  settings.end();
  LittleFS.end();

  // Timer-only hibernation. Settings and the last image live in flash, so
  // RTC peripherals and RTC SLOW/FAST memory need not stay powered.
  // This IDF uses reference counts on ON/OFF requests. Leave the unused
  // RTC domains on AUTO, and balance our explicit FAST memory request.
  esp_sleep_pd_config(ESP_PD_DOMAIN_RTC_FAST_MEM, ESP_PD_OPTION_ON);
  esp_sleep_pd_config(ESP_PD_DOMAIN_RTC_FAST_MEM, ESP_PD_OPTION_OFF);
  Serial.printf("Abfragetakt: %u min, Timer-Schlaf: %lu ms (0 = bis Neustart)\n",
                sleepMs ? minutes : 0, sleepMs);
  if (watchingWakeCycle) esp_task_wdt_reset();
  Serial.flush();
  esp_deep_sleep_start();
}

void loop() {}
