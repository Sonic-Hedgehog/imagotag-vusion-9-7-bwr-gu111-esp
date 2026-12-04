# OpenEPaperLink VAP

Die Go-Brücke verbindet **Imagotag VUSION 9.7 BWR GU111 - ESP** mit der Weboberfläche und den APIs von OpenEPaperLink. Der Original-AP läuft als unverändertes ESP32_S3_SIMPLE_AP-Image im Espressif ESP32-S3-Emulator. Der für die Dokumentation gepinnte Upstream-Quellstand liegt als Git-Submodul unter `upstream/OpenEPaperLink`.

## Betrieb

- [Docker Compose und LAN-Zugriff](../wiki/VAP-und-Docker.md) beschreibt die vollständige Installation mit persistentem Flash.
- [Bildpfad und Protokoll](../wiki/Bildpfad-und-Protokoll.md) beschreibt den Frame-Abruf und die HTTP- und UDP-Schnittstellen.
- [Home Assistant](../wiki/Home-Assistant.md) beschreibt die HACS-Integration, Entitäten und Bildaufträge.

## Entwicklung

Das Laufzeit-Image basiert auf Scratch und enthält das statisch kompilierte Go-Programm. Der Prozess läuft ohne Root. Ohne die Upstream-Variablen bietet der Dienst im Standalone-Modus eine kleine HTTP-Simulation.

```shell
# Im Ordner OpenEPaperLink-VAP
go test ./...
docker build -t oepl-vap:0.4.6 .
docker run --rm -p 127.0.0.1:8080:8080 oepl-vap:0.4.6
curl http://127.0.0.1:8080/healthz
```

Die Tests prüfen die Bildwarteschlange, Bestätigungen, stabile Bild-ETags und die Aufbereitung der WLAN-Telemetrie. Beim Docker-Build werden sie automatisch ausgeführt.

[Original-AP und Funkprotokoll](https://github.com/OpenEPaperLink/OpenEPaperLink)
