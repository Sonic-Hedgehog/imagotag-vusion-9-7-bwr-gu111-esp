# Wiki · Imagotag VUSION 9.7 BWR GU111 - ESP

Der ESP32 betreibt das aus einem Preisschild ausgebaute 9,7-Zoll-BWR-Panel über SPI. Der VAP stellt die Bedienoberfläche des emulierten OpenEPaperLink-APs bereit. Der Tag holt seine Bilder per WLAN ab. Der RAM des ESP32 hält jeweils eine Bildebene, während LittleFS das letzte vollständige Bild speichert.

| Thema | Hier findest du |
|---|---|
| [Hardware](Hardware.md) | Panel, Steuersignale, MOSFET und Batterie-ADC |
| [Tag-Firmware](Tag-Firmware.md) | Arduino-Build, Flashen, offenes Setup-WLAN und Deep Sleep |
| [VAP und Docker](VAP-und-Docker.md) | Docker Compose, emulierter Flash, LAN-Zugriff und Standalone-Simulator |
| [Home Assistant](Home-Assistant.md) | HACS, Sensorentitäten und Bildaufträge |
| [Bildpfad und Protokoll](Bildpfad-und-Protokoll.md) | HTTP, UDP, BWR-Daten, Warteschlange und Bestätigung |
| [Fehlersuche](Fehlersuche.md) | Serielle Ausgabe, Netzwerk, Bild und Messwerte |

Die Anleitung beschreibt den Aufbau mit einem ESP32 MiniKit und einem vordefinierten WLAN-Tag. Für einen zweiten Tag werden die Tag-ID und die Zuordnung in der Brücke separat benötigt.
