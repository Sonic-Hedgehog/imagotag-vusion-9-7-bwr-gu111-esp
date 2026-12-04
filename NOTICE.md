# Quellen und Lizenzen

- `VUSION97_ESP/EPD_Driver.*` und `VUSION97_ESP/EPD_Configuration.h` basieren auf dem Treiber von Pervasive Displays. Die ursprünglichen Copyright- und Lizenzhinweise stehen in den Dateien. Die Anpassungen betreffen Dual-Controller-Transfers, Versorgung und BUSY-Fehlerbehandlung. Die Konfigurationsdatei verweist für die Basic Edition auf CC BY-NC-SA 4.0. [Pervasive Displays](https://github.com/PervasiveDisplays/EPD_Driver_GU_large)
- Das Git-Submodul unter `OpenEPaperLink-VAP/upstream/OpenEPaperLink` enthält den referenzierten Quellstand. Seine Lizenz ist CC BY-NC-SA 4.0. Das AP-Image wird beim Docker-Build direkt aus dem offiziellen Release 3.01 geladen. [Upstream-Lizenz](https://github.com/OpenEPaperLink/OpenEPaperLink/blob/master/LICENSE) · [Release 3.01](https://github.com/OpenEPaperLink/OpenEPaperLink/releases/tag/3.01)
- Der emulierte AP nutzt den Espressif ESP-Emulator, der beim Build separat geladen wird. [Espressif ESP-Emulator 1.3.0](https://github.com/espressif/esp-emulator/releases/tag/v1.3.0)
- Die Go-Brücke verwendet Gorilla WebSocket unter dessen BSD-2-Clause-Lizenz. [Lizenztext](https://github.com/gorilla/websocket/blob/v1.5.3/LICENSE)
