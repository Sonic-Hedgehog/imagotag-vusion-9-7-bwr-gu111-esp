# Fehlersuche

| Symptom | Prüfen |
|---|---|
| Das Display bleibt weiss oder zeigt Linien | Gemeinsame Masse, GPIO 17, beide Chip-Selects sowie Reset, D/C und BUSY mit dem [GPIO-Plan](Hardware.md) vergleichen. Den Farbtest flashen und das Ergebnis im seriellen Monitor lesen. |
| Das Setup-Portal erscheint nicht | ESP32 vollständig stromlos machen oder EN drücken. Der Bootablauf öffnet das Portal nur, wenn WLAN oder VAP fehlschlagen. Nach einem Neustart ist das offene Setup-WLAN für rund zwei Minuten erreichbar. |
| Der Tag meldet sich, das Bild ändert sich nicht | `/get_db` auf `pending` und `updatecount` prüfen. Im seriellen Log bedeutet 304, dass der Bildstand bereits identisch ist. Bei HTTP 200 folgt im Erfolgsfall `VAP-Bild angezeigt.` |
| VAP erreichbar, AP-Inhalte fehlen | `/healthz` und `/sysinfo` getrennt prüfen. `docker compose logs -f vap upstream` zeigt Brücken- und AP-Fehler. Im frisch aufgesetzten Emulator das interne WLAN und die Tagdefinition prüfen. |
| Home Assistant meldet Timeout | Den VAP vom Home-Assistant-Server selbst mit `curl` prüfen. Erwartet wird die VAP-Startseite am konfigurierten TCP-Port. Die Hostadresse kann nach einem WLAN-Wechsel anders sein. |
| Entitäten erscheinen ausgegraut | In Home Assistant bei den Geräte-Entitäten den Status **Deaktiviert** filtern und die gewünschten Entitäten aktivieren. |
| Batterie fehlt | `/device/status` auf `batteryAdcMv` und `batteryMv` prüfen. Ein Wert unter 1,7 V nach der Teilerumrechnung wird verworfen. Messleitung, gemeinsame Masse, Packspannung und Teiler prüfen. |
| Chiptemperatur wirkt zu hoch | Der klassische ESP32 liefert einen ROM-Sensorwert. Die Firmware misst zuerst vor dem WLAN-Start. Für eine belastbare Oberflächentemperatur ist eine Vergleichsmessung am Board erforderlich. |

## Diagnosekommandos

```shell
docker compose ps --all
docker compose logs --tail 100 vap upstream
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS http://127.0.0.1:8080/sysinfo
curl -fsS http://127.0.0.1:8080/device/status
curl -fsS 'http://127.0.0.1:8080/get_db?mac=0200000000000097'
```

Das Taglog läuft mit **115200 Baud**. `Weckursache 4` kennzeichnet beim ESP32 ein Timer-Wecken. Ein fehlgeschlagener Bildabruf wird beim nächsten Check-in wiederholt. Bei `BUSY-Timeout` wurde der Panelrefresh abgebrochen.
