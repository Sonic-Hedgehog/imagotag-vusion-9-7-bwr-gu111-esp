# OpenEPaperLink VAP

Der offizielle OpenEPaperLink-Quellcode ist als Git-Submodul unter
upstream/OpenEPaperLink eingebunden. Darin liegt unter ESP32_AP-Flasher
das originale AP-Projekt mit PlatformIO-Konfiguration, Firmware und
Weboberfläche. Bei einem neuen Checkout lädt
`git submodule update --init --recursive` den festgelegten Stand.

Die laufende Installation ist unter **http://192.168.10.152**
erreichbar. Mit gesetzten Upstream-Adressen leitet der Go-Dienst die
Originaloberfläche, deren HTTP-API und den WebSocket weiter. Die
WLAN-Firmware des Lidl-Panels findet die Brücke per UDP und nutzt
denselben HTTP-Port für ihre Bild- und Batteriedaten.

## Originalen OpenEPaperLink-AP starten

Dockerfile.upstream startet das unveränderte ESP32_S3_SIMPLE_AP-Release 3.01
im ESP32-S3-Emulator von Espressif auf Linux x86-64. Die Firmware- und
Emulator-Downloads werden beim Build per SHA-256 geprüft. Das virtuelle
Board verbindet Radio-TX (GPIO 2) mit Radio-RX (GPIO 1). Damit erkennt
die Original-Firmware den vorgesehenen Modus ohne Funkmodul und erzeugt
native Inhalte wie «Current date». Der VAP zeigt mit `OEPL_VAP_MODE=1`
den Status «VAP Mode» im Radio-Bereich der Oberfläche an.

```powershell
docker network create oepl-bridge
docker build -f Dockerfile.upstream -t oepl-upstream:3.01-jumper .
docker run -d --name oepl-upstream --restart unless-stopped --network oepl-bridge -p 127.0.0.1:18080:18080 -p 127.0.0.1:16033:16033/udp oepl-upstream:3.01-jumper
```

Bei einem neu angelegten Original-AP unter http://127.0.0.1:18080/setup
das **interne emulierte WLAN** myssid mit mypassword wählen. Diese Daten
gelten nur im Emulator. Den Container nach dem Speichern einmal
mit `docker stop oepl-upstream` und `docker start oepl-upstream` neu starten.
Der emulierte Flash wird beim sauberen Anhalten gespeichert.

Nach dem ersten Check-in bei einem frischen AP-Flash die Tagdefinition
installieren. Die folgende Zeile erwartet einen initialisierten
upstream/OpenEPaperLink-Checkout.

```powershell
curl.exe -f -F "path=/tagtypes/2E.json" -F "file=@upstream/OpenEPaperLink/resources/tagtypes/2E.json" http://127.0.0.1:18080/littlefs_put
```

## Go-Dienst für das Lidl-Display

Ohne Upstream-Adressen startet der Go-Dienst als lokaler Simulator für einen
Teil der HTTP-API des OpenEPaperLink Access Points.
Beim Start steht ein virtuelles Lidl-9,7-Zoll-Label mit der Demo-MAC
0200000000000097 bereit. Bild-Uploads werden sofort als simuliert angekommen
verbucht. Ein ESP32 mit der benachbarten Lidl97_VAP_Firmware kann das für
sein Spectra-Panel gerasterte Bild abrufen. Bild, Zähler und letzte
Batteriemessung liegen im RAM.

Die echte OpenEPaperLink-Firmware besteht aus AP- und Tag-Firmware. Für reale
OEPL-Funktags braucht der AP passende Funkhardware und das Tag passende
Firmware. Der Standalone-Simulator bietet die oben beschriebene HTTP-API.

- [OpenEPaperLink-Firmware und Funkprotokoll](https://github.com/OpenEPaperLink/OpenEPaperLink)
- [Webserver der AP-Firmware](https://github.com/OpenEPaperLink/OpenEPaperLink/blob/master/ESP32_AP-Flasher/src/web.cpp)

## Docker

Im Ordner OpenEPaperLink-VAP ausführen.

```powershell
docker build -t oepl-vap:0.4.5 .
docker run --rm --name oepl-vap -p 127.0.0.1:8080:8080 oepl-vap:0.4.5
```

Das Laufzeit-Image basiert auf scratch und enthält nur das statisch
kompilierte Go-Programm. Der Prozess läuft ohne Root-Rechte.

## Testen

```powershell
curl.exe http://127.0.0.1:8080/healthz
curl.exe http://127.0.0.1:8080/get_db
curl.exe -f -F "mac=0200000000000097" -F "file=@LKW.bmp" http://127.0.0.1:8080/imgupload
```

Für den Upload den Pfad zur eigenen Datei einsetzen. Die Vorschau liegt unter
http://127.0.0.1:8080/sim/image. Unterstützt werden BMP, JPEG und PNG bis 4 MiB.
Die Vorschau liefert das Originalbild in seinem Dateiformat.

| Route | Verhalten |
|---|---|
| GET /get_db | Tag-Liste, optional mit mac oder pos, mit letzter Batteriespannung |
| GET /sysinfo | Name, Simulatorversion und Simulationskennzeichen |
| POST /imgupload | Multipart-Upload mit mac und file |
| GET /sim/image | Zuletzt hochgeladene Datei |
| GET /device/frame | BWR-Bildebenen für den ESP32 mit If-None-Match und optional batteryMv |
| GET /healthz | Status des HTTP-Dienstes |

## Betrieb mit dem ESP32

Auf dem laufenden Windows-Rechner lauscht `oepl-vap-loopback` auf
`127.0.0.1:18081`. Die Windows-TCP-Portweiterleitung verbindet
`192.168.10.152:80` mit diesem Listener. Die Regel
`OEPL-VAP-LAN-TCP-80` gilt für das lokale Subnetz `192.168.10.0/24`.
Die VAP-Erkennung meldet den HTTP-Standardport 80.
Der ESP32 verwendet hier die LAN-Adresse als Alternative zum UDP-Broadcast.
Der emulierte AP speichert seinen Flash im Docker-Volume
`oepl-upstream-vap-state`.

### Direkte Veröffentlichung in einem anderen Netzwerk

Den Container an die LAN-Adresse des Docker-Rechners binden und UDP 37020
veröffentlichen. Im Beispiel ist 192.168.10.152 die Adresse von Windows.

```powershell
docker build -t oepl-vap:0.4.5 .
docker run -d --name oepl-vap-lan --restart unless-stopped --network oepl-bridge --read-only -e VAP_ADVERTISE_PORT=80 -e OEPL_VAP_MODE=1 -e OEPL_UPSTREAM_HTTP=http://oepl-upstream:18080 -e OEPL_UPSTREAM_UDP=oepl-upstream:16033 -p 192.168.10.152:80:8080 -p 37020:37020/udp oepl-vap:0.4.5
curl.exe -f -F "mac=0200000000000097" -F "file=@LKW.jpg" http://192.168.10.152/imgupload
```

Der ESP32 sucht per UDP-Broadcast auf Port 37020 und lädt das Bild per HTTP.
Falls Broadcasts im WLAN gefiltert werden, im Setup die Hostadresse mit
Port eingeben. Die Brücke meldet das Gerät als Tag **0200000000000097**
am Original-AP an. Der VAP liest den ersten Auftrag aus der nativen
Bildwarteschlange. Ein bereits angezeigtes Bild wird anhand der Prüfsumme
bestätigt. Wenn nach einem angenommenen Bild-Upload im AP kein passender
nativer Frame verfügbar ist, liefert die Brücke ihre BWR-Aufbereitung
des Uploads. Diese Ersatzübertragung quittiert keinen nativen AP-Auftrag.
Unter `/device/status` stehen Name **ESP 9.7" BRW**, WLAN-MAC, IP,
Signalstärke und Batterie des letzten WLAN-Check-ins. Die originale
Tag-Liste übernimmt mV und RSSI. Der Prozentwert und der ADC-Rohwert
stehen unter `/device/status`. Im VAP-Modus steht die gemeldete
Chiptemperatur in der Tag-Karte. Das Display holt neue
Inhalte bei seinem nächsten Check-in. Der Upload im LAN ist ohne Anmeldung
erreichbar und für ein vertrauenswürdiges lokales Netz gedacht. BMP muss unkomprimiert und
24- oder 32-Bit sein. Die Auflösung des Eingabebilds darf in jeder Richtung
bis zu 4096 Pixel betragen.

Ist der Original-AP kurzzeitig unerreichbar, bestätigt die Brücke trotzdem
den WLAN-Check-in und liefert HTTP 204 ohne Bild. Der ESP32 behält das
vorhandene Bild und versucht es beim nächsten Check-in erneut.

### Physischer OpenEPaperLink-AP

Die WLAN-Firmware des Displays spricht mit der Go-Brücke. Ein physischer
AP kann die Original-Firmware behalten und per HTTP und OEPL-AP-Synchronisation
hinter der Brücke betrieben werden. `OEPL_UPSTREAM_HTTP` zeigt auf den
physischen AP und `OEPL_UPSTREAM_UDP` auf die vom AP verwendete
Multicast-Adresse (Standard `239.10.0.1:16033`) oder den konfigurierten
Broadcast. Das Netzwerk des Brückenprozesses muss UDP-Multicast bzw.
Broadcast bis zum AP durchlassen. Das Gerät bleibt im WLAN mit der Brücke
verbunden. An einem physischen AP wurde diese Kombination noch nicht geprüft.

## Home Assistant

Bei der OpenEPaperLink-HACS-Integration die aktuelle LAN-Adresse des
Windows-Rechners manuell als Host angeben. Im Netz `192.168.10.0/24` ist
das **192.168.10.152**. Im WLAN `Beispiel-IoT` lautet der Host
**10.42.43.152**. Die Windows-Regel `OEPL-VAP-HA-IOT-TCP-80` erlaubt
dort den Zugriff von Home Assistant unter `10.42.40.10`. Die Regel
`OEPL-VAP-TAG-IOT-TCP-80` erlaubt den Check-in des Tags unter
`10.42.43.162`. Beide VAP-Adressen nutzen den HTTP-Standardport 80.

Die Erkennung per DHCP des Original-APs ist für diesen Aufbau nicht
eingerichtet. Die Brücke reicht die Startseite,
`/get_db`, `/sysinfo`, `/tagtypes/2E.json`, `/ws` und den
`/imgupload`-Aufruf durch. Ein eigener Home-Assistant-Server ist in
diesem Workspace nicht eingerichtet. Die WLAN-Firmware unterstützt
Bildabruf und Batterieübermittlung. Geräte-OTA, die Funkprotokolle und
Hardwareaktionen für reale Funk-Tags sind nicht Teil dieser Anbindung.

[Die HACS-Integration](https://github.com/OpenEPaperLink/Home_Assistant_Integration/blob/main/custom_components/open_epaper_link/sensor.py)
legt Inhaltsmodus, letzte und nächste Anmeldung sowie nächstes
Update standardmässig deaktiviert an. Die Werte kommen aus `/get_db`
und den Tag-Nachrichten über `/ws`. In Home Assistant lassen sich die
Entitäten in der Geräteliste aktivieren. Der Tag meldet die Temperatur
seines ESP32-Chips, WLAN-RSSI, Batteriespannung, den Weckgrund und das
geplante Abfrageintervall. Die nächste Anmeldung basiert auf diesem
Intervall. Inhaltsmodus, Bildwarteschlange und nächstes Update liefert
weiterhin der AP. Home Assistant berechnet den Batteriestand aus der
Batteriespannung, sobald eine gültige Messung vorliegt. Das Feld LQI
gehört zum OpenEPaperLink-Funkprotokoll und besitzt beim WLAN-Tag keinen
Messwert.
