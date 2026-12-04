# Imagotag VUSION 9.7 BWR GU111 - ESP

Dieses Projekt verbindet ein ausgebautes 9,7-Zoll-Preisschild mit OpenEPaperLink. Ein MH ET LIVE ESP32 MiniKit steuert das zweigeteilte 960 × 672 Pixel grosse E-Paper in Schwarz, Weiss und Rot. Der Tag holt Bilder per WLAN ab und schläft zwischen den Check-ins. Home Assistant kann ihn über seine OpenEPaperLink-Integration ansteuern.

```mermaid
flowchart LR
  HA[Home Assistant] <-->|HTTP und WebSocket| VAP[Go-VAP]
  VAP <-->|HTTP und OEPL-UDP| AP[OpenEPaperLink 3.01 im ESP32-S3-Emulator]
  ESP[ESP32-Tag] <-->|WLAN und HTTP| VAP
  ESP -->|SPI mit zwei Chip-Selects| EPD[9,7-Zoll-BWR-Panel]
```

## Schnellstart

1. [GPIO-Belegung und Versorgung](wiki/Hardware.md) prüfen. Der Displaytest hilft beim Testen beider Panelhälften und aller drei Farben.
2. [VAP mit Docker Compose](wiki/VAP-und-Docker.md) starten und den emulierten AP einrichten.
3. [ESP32-Firmware bauen und einrichten](wiki/Tag-Firmware.md). Im Setup-Portal die LAN-Adresse des VAP angeben, falls der Tag ihn per UDP nicht findet.
4. Die Tag-Karte im VAP öffnen und einen Bildauftrag senden. Per [Home Assistant](wiki/Home-Assistant.md) sind Bildaufträge und Telemetrie ebenfalls verfügbar.

## Projektdateien

| Pfad | Inhalt |
|---|---|
| [VUSION97_ESP](VUSION97_ESP/) | Arduino-Sketch, Dual-Controller-Treiber und BWR-Statusseiten |
| [VUSION97_Displaytest](VUSION97_Displaytest/) | Lokales Testbild aus Schwarz, Weiss und Rot |
| [OpenEPaperLink-VAP](OpenEPaperLink-VAP/) | Go-Brücke, Dockerfiles, Tests und gepinnter Upstream-Quellstand |
| [compose.yaml](compose.yaml) | VAP und emulierter AP mit persistentem Flash |
| [GitHub-Wiki](https://github.com/Sonic-Hedgehog/imagotag-vusion-9-7-bwr-gu111-esp/wiki) | Aufbau, Einrichtung, Betrieb und Fehlersuche |

Getestet mit ESP32-Tag 0.2.5, VAP 0.4.6, OpenEPaperLink 3.01 und Espressif ESP-Emulator 1.3.0 auf Linux x86-64. Die Funkanbindung für unveränderte OEPL-Funktags erfordert einen physischen AP mit passendem Funkmodul.

## Feedback und Unterstützung

KI hat mich bei der Entwicklung, Fehlersuche und Dokumentation unterstützt.

Wenn etwas nicht funktioniert, [eröffne bitte ein Issue](https://github.com/Sonic-Hedgehog/imagotag-vusion-9-7-bwr-gu111-esp/issues/new). Beschreibe kurz das Problem und welche Firmware- oder VAP-Version du verwendest.

Wenn dir das Projekt geholfen hat, freue ich mich über einen Kaffee.

<a href="https://buymeacoffee.com/sonic.hedgehog"><img src="https://cdn.buymeacoffee.com/buttons/v2/default-yellow.png" width="200" alt="Buy me a coffee"></a>

## Quellen und Lizenzen

Der Paneltreiber basiert auf Pervasive Displays. Das emulierte AP-Image stammt von OpenEPaperLink. Hinweise und Lizenzzuordnung stehen unter [Quellen und Lizenzen](NOTICE.md).
