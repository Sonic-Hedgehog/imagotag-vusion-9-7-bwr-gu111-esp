# OpenEPaperLink VAP

Lokaler Simulator für einen Teil der HTTP-API des OpenEPaperLink Access Points.
Beim Start steht ein virtuelles Lidl-9,7-Zoll-Label mit der Demo-MAC
0200000000000097 bereit. Bild-Uploads werden sofort als simuliert angekommen
verbucht. Das letzte Bild und der Zähler liegen im RAM.

Die echte OpenEPaperLink-Firmware besteht aus AP- und Tag-Firmware. Für reale
OEPL-Funktags braucht der AP passende Funkhardware und das Tag passende
Firmware. Dieser Container simuliert die HTTP-Seite. Funk, Hotspot,
WebSocket und OTA gehören nicht zur Implementierung.

- [OpenEPaperLink-Firmware und Funkprotokoll](https://github.com/OpenEPaperLink/OpenEPaperLink)
- [Webserver der AP-Firmware](https://github.com/OpenEPaperLink/OpenEPaperLink/blob/master/ESP32_AP-Flasher/src/web.cpp)

## Docker

Im Ordner OpenEPaperLink-VAP ausführen.

```powershell
docker build -t oepl-vap:0.1.0 .
docker run --rm --name oepl-vap -p 127.0.0.1:8080:8080 oepl-vap:0.1.0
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
| GET /get_db | Tag-Liste, optional mit mac oder pos |
| GET /sysinfo | Name, Simulatorversion und Simulationskennzeichen |
| POST /imgupload | Multipart-Upload mit mac und file |
| GET /sim/image | Zuletzt hochgeladene Datei |
| GET /healthz | Status des HTTP-Dienstes |
