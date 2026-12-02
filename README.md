# OpenEPaperLink VAP

Der offizielle OpenEPaperLink-Quellcode ist als Git-Submodul unter
upstream/OpenEPaperLink eingebunden. Darin liegt unter ESP32_AP-Flasher
das originale AP-Projekt mit PlatformIO-Konfiguration, Firmware und
Weboberfläche. Bei einem neuen Checkout lädt
`git submodule update --init --recursive` den festgelegten Stand.

Der Standard-Docker-Build baut den Go-Dienst. Die WLAN-Firmware des
Lidl-Panels kommuniziert mit diesem Dienst über UDP-Discovery und HTTP.

## Originalen OpenEPaperLink-AP starten

Dockerfile.upstream startet das unveränderte BLE_ONLY_AP-Release 3.01
im ESP32-S3-Emulator von Espressif auf Linux x86-64. Die Firmware- und
Emulator-Downloads werden beim Build per SHA-256 geprüft.

```powershell
docker build -f Dockerfile.upstream -t oepl-upstream:3.01 .
docker run --rm --name oepl-upstream -p 127.0.0.1:18080:18080 oepl-upstream:3.01
```

Die Originaloberfläche ist unter http://127.0.0.1:18080 erreichbar.
Verifiziert wurden die Oberfläche, die Setup-Seite, /sysinfo und /get_db.
Der Testcontainer hat noch keine Anbindung an das Lidl-WLAN-Display oder
an reale Funk-Tags. Die Tagliste ist in diesem Stand leer.

## Go-Dienst für das Lidl-Display

Lokaler Simulator für einen Teil der HTTP-API des OpenEPaperLink Access Points.
Beim Start steht ein virtuelles Lidl-9,7-Zoll-Label mit der Demo-MAC
0200000000000097 bereit. Bild-Uploads werden sofort als simuliert angekommen
verbucht. Ein ESP32 mit der benachbarten Lidl97_VAP_Firmware kann das für
sein Spectra-Panel gerasterte Bild abrufen. Bild, Zähler und letzte
Batteriemessung liegen im RAM.

Die echte OpenEPaperLink-Firmware besteht aus AP- und Tag-Firmware. Für reale
OEPL-Funktags braucht der AP passende Funkhardware und das Tag passende
Firmware. Dieser Container simuliert die HTTP-Seite. Funk, Hotspot,
WebSocket und OTA gehören nicht zur Implementierung.

- [OpenEPaperLink-Firmware und Funkprotokoll](https://github.com/OpenEPaperLink/OpenEPaperLink)
- [Webserver der AP-Firmware](https://github.com/OpenEPaperLink/OpenEPaperLink/blob/master/ESP32_AP-Flasher/src/web.cpp)

## Docker

Im Ordner OpenEPaperLink-VAP ausführen.

```powershell
docker build -t oepl-vap:0.2.0 .
docker run --rm --name oepl-vap -p 127.0.0.1:8080:8080 oepl-vap:0.2.0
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

Den Container an die LAN-Adresse des Docker-Rechners binden und UDP 37020
veröffentlichen. Im Beispiel ist 192.168.10.152 die Adresse von Windows.

```powershell
docker build -t oepl-vap:0.2.0 .
docker run --rm --name oepl-vap-lan --read-only -e VAP_ADVERTISE_PORT=8081 -p 192.168.10.152:8081:8080 -p 37020:37020/udp oepl-vap:0.2.0
curl.exe -f -F "mac=0200000000000097" -F "file=@LKW.jpg" http://192.168.10.152:8081/imgupload
```

Der ESP32 sucht per UDP-Broadcast auf Port 37020 und lädt das Bild per HTTP.
Falls Broadcasts im WLAN gefiltert werden, im Setup die Hostadresse mit
Port eingeben. Der Upload im LAN ist ohne Anmeldung erreichbar und für
ein vertrauenswürdiges lokales Netz gedacht. BMP muss unkomprimiert und
24- oder 32-Bit sein. Die Auflösung des Eingabebilds darf in jeder Richtung
bis zu 4096 Pixel betragen.
