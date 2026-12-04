# VAP und Docker

## Emulierten AP und Brücke starten

Voraussetzung ist Docker mit dem Compose-Plugin und einem x86-64-Linux-Container-Backend. Das gilt auch für Docker Desktop unter Windows. `compose.yaml` steht im Projektstamm.

```shell
git submodule update --init --recursive
docker compose up -d --build
docker compose ps --all
```

Die Standardbindungen sind `127.0.0.1:8080` für den VAP und `127.0.0.1:18080` für den direkten Zugriff auf den emulierten AP. `ap-init` legt beim ersten Start eine Kopie des unveränderten OpenEPaperLink-Images im Named Volume `ap-state` an. `upstream` nutzt dieses Image als persistenten Flash. `vap` läuft ohne Root als statische Go-Anwendung in einem Scratch-Image.

Beim ersten Start unter **http://127.0.0.1:18080/setup** das emulierte WLAN `myssid` mit `mypassword` auswählen. Diese Zugangsdaten gehören zum virtuellen Netzwerk des Emulators. Danach den AP sauber neu starten.

```shell
docker compose restart upstream
curl http://127.0.0.1:8080/healthz
curl http://127.0.0.1:8080/sysinfo
```

Falls die Tagdefinition fehlt, die mitgelieferte Originaldefinition für Typ `2E` hochladen. Der Pfad setzt ein initialisiertes Git-Submodul voraus.

```shell
curl -f -F "path=/tagtypes/2E.json" \
  -F "file=@OpenEPaperLink-VAP/upstream/OpenEPaperLink/resources/tagtypes/2E.json" \
  http://127.0.0.1:18080/littlefs_put
```

`docker compose stop` oder `docker compose down` stoppt die Dienste und belässt das Named Volume. Beim regulären Stoppen speichert der Emulator seinen Flash. Das Volume enthält die AP-Konfiguration und die Tag-Datenbank.

Bei einem Upgrade einer bestehenden Compose-Installation den bisherigen Projektnamen mit `docker compose -p lidl97-openepaperlink up -d --build` oder über `COMPOSE_PROJECT_NAME` beibehalten. So verwendet Compose das vorhandene AP-Volume weiter. Neue Installationen verwenden standardmässig `imagotag-vusion-9-7-bwr-gu111-esp`.

## Zugriff aus dem WLAN

`.env.example` als `.env` kopieren und `VAP_BIND_ADDRESS` auf die IP des Docker-Rechners setzen, zum Beispiel `192.168.1.50`. `VAP_HTTP_PORT=80` erlaubt die Eingabe des Hosts ohne Port. Die Firewall muss die Verbindungen des Tags und von Home Assistant an der gewählten Adresse durchlassen. Auf Windows kann bei Problemen mit direkter LAN-Bindung eine gezielte TCP-Weiterleitung auf den lokalen Docker-Port eingerichtet werden.

Der HTTP-Standardport ist 80, der Discovery-Port im WLAN ist UDP 37020. Docker und Access Points können Broadcasts filtern. In diesem Fall den VAP-Host im Setup des Tags manuell eintragen. Der HTTP-Zugang zum emulierten Original-AP bleibt für Diagnose am Rechner auf Loopback.

### Windows-Weiterleitung als Alternative

Wenn Docker Desktop den VAP auf diesem Rechner nur lokal bereitstellt, in `.env` `VAP_BIND_ADDRESS=127.0.0.1` und `VAP_HTTP_PORT=18081` setzen. In einer administrativen PowerShell eine TCP-Weiterleitung von der LAN-IP auf Port 80 zu diesem Backend einrichten. Die Beispieladressen sind durch die IPs des eigenen Rechners, Tags und Home-Assistant-Servers zu ersetzen.

```powershell
$vapHost = '192.168.1.50'
$clients = @('192.168.1.70', '192.168.1.71')
netsh interface portproxy add v4tov4 listenaddress=$vapHost listenport=80 connectaddress=127.0.0.1 connectport=18081
New-NetFirewallRule -Name 'VUSION97-VAP-TCP-80' -DisplayName 'VUSION97 VAP HTTP' `
  -Direction Inbound -Action Allow -Protocol TCP -LocalAddress $vapHost `
  -LocalPort 80 -RemoteAddress $clients
```

In diesem Aufbau den VAP-Host im Tag-Portal manuell eintragen. Der Windows-Portproxy leitet TCP weiter. Die UDP-Erkennung muss gegebenenfalls separat bereitgestellt werden. Für die Kontrolle `netsh interface portproxy show all` und `curl.exe http://192.168.1.50/healthz` verwenden.

## Images und alternative Betriebsarten

Das Upstream-Dockerfile prüft die Downloads von OpenEPaperLink 3.01 und Espressif ESP-Emulator 1.3.0 per SHA-256. Das virtuelle Board verbindet GPIO 2 mit GPIO 1 und signalisiert der AP-Firmware den Betrieb ohne Funkmodul.

| Variable | Aufgabe |
|---|---|
| `OEPL_UPSTREAM_HTTP` | HTTP-Adresse des emulierten oder physischen APs aus Sicht des VAP |
| `OEPL_UPSTREAM_UDP` | Ziel für OpenEPaperLink-AP-Synchronisation, Port 16033 |
| `OEPL_VAP_MODE` | `1` aktiviert «VAP Mode», die Anzeige des Chipwerts und die Aufbereitung grosser JPEGs für den Emulator |
| `VAP_ADVERTISE_PORT` | TCP-Port, den die UDP-Discovery an den Tag meldet |

Ohne Upstream-Variablen läuft die Go-Anwendung als kleiner Standalone-Simulator. Er eignet sich für Upload- und API-Tests und hält seine Daten im RAM. Das Projekt dokumentiert den physischen AP hinter der Brücke als mögliche Betriebsart. Der durchgetestete Aufbau verwendet den Emulator.

```shell
docker build -t oepl-vap:0.4.7 OpenEPaperLink-VAP
docker run --rm -p 127.0.0.1:8080:8080 oepl-vap:0.4.7
```

[OpenEPaperLink-Release 3.01](https://github.com/OpenEPaperLink/OpenEPaperLink/releases/tag/3.01) · [Espressif ESP-Emulator](https://github.com/espressif/esp-emulator)
