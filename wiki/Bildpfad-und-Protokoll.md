# Bildpfad und Protokoll

## Vom Bildauftrag zum Panel

Der Browser und Home Assistant erreichen die OpenEPaperLink-Oberfläche und -API über die Go-Brücke. Der emulierte AP erzeugt native Bilder für den Tag-Typ `0x2E`. Der WLAN-Tag meldet sich beim VAP, der den regulären Tag-Check-in über OEPL-UDP an den AP übermittelt. Bei Uploads kann der VAP JPEG, PNG oder unkomprimierte 24-/32-Bit-BMPs auch selbst in BWR rastern.

```mermaid
sequenceDiagram
  participant AP as OpenEPaperLink-AP
  participant VAP
  participant Tag as ESP32
  Tag->>VAP: GET /device/frame mit ETag und Telemetrie
  VAP->>AP: OEPL-UDP Check-in
  VAP->>AP: GET /getdata mit der ersten wartenden Version
  VAP-->>Tag: Neue Bildebenen mit ETag
  Tag->>Tag: Cache schreiben und Panel auffrischen
  Tag->>VAP: Nächster Check-in mit ETag des angezeigten Bilds
  VAP->>AP: OEPL-UDP Transferbestätigung
```

Der VAP dreht native Bilder zurück in das 960 × 672-Querformat und zerlegt sie in vier 40 320 Byte grosse Ebenen. Die Reihenfolge ist Master-Schwarz, Master-Rot, Slave-Schwarz und Slave-Rot. Ein vollständiger Frame belegt 161 280 Byte. Der Tag schreibt immer in den freien von zwei Cache-Slots. Der angezeigte ETag wird erst nach erfolgreichem Refresh übernommen. Ein gleicher ETag verhindert unnötige Voll-Refreshs.

## Schnittstellen

| Schnittstelle | Bedeutung |
|---|---|
| UDP 37020 | `OEPL-VAP DISCOVER 1` und Antwort `OEPL-VAP HERE 1 <HTTP-Port>` |
| HTTP `/device/frame` | Tag-Check-in. HTTP 200 liefert einen neuen Frame, 304 bestätigt denselben Frame und 204 bedeutet momentan kein Bild |
| HTTP `/device/status` | Letzter WLAN-Check-in mit Tag-ID, WLAN-MAC, IP, Temperatur, RSSI, Batterie-ADC und Bild-ETag |
| HTTP `/get_db` und `/ws` | Original-AP-Daten, ergänzt um tatsächlich gemeldete WLAN-Telemetrie |
| HTTP `/healthz` | Die Go-Brücke läuft |
| HTTP `/sysinfo` | Diagnose des dahinterliegenden APs. Im Standalone-Modus Simulatorinformation |
| HTTP POST `/imgupload` | Multipart-Felder `mac` und `file`. JPEG, PNG oder unkomprimiertes BMP bis 4 MiB und 4096 × 4096 Pixel |

```shell
curl -f -F "mac=0200000000000097" -F "file=@mein-bild.jpg" \
  http://127.0.0.1:8080/imgupload
```

Die lokale WLAN-Brücke kann auch bei einem vorübergehend nicht erreichbaren Original-AP einen Check-in mit 204 bestätigen. Das Display behält sein Bild. Die Diagnose des Original-APs erfolgt in diesem Fall über `/sysinfo` und den Containerlog.
