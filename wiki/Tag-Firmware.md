# Tag-Firmware

## Bauen und flashen

In der Arduino IDE den Sketch `VUSION97_ESP/VUSION97_ESP.ino` öffnen. Firmware 0.2.5 wurde mit dem Board-Kern **ESP32 3.0.7**, **Adafruit GFX 1.11.11** und dem Board **MH ET LIVE ESP32MiniKit** gebaut. Die serielle Ausgabe läuft mit 115200 Baud.

```shell
arduino-cli compile --fqbn esp32:esp32:mhetesp32minikit VUSION97_ESP
arduino-cli upload --fqbn esp32:esp32:mhetesp32minikit -p COM13 VUSION97_ESP
```

`COM13` steht im Beispiel für den tatsächlich erkannten Port. Beim Aktualisieren einer vorhandenen Installation den Flash-Erase in der IDE ausgeschaltet lassen. Die WLAN-Einstellungen stehen in NVS und der Bildcache in LittleFS.

## Einrichten

Beim Einschalten prüft der Tag das gespeicherte WLAN und macht einen regulären VAP-Check-in. Scheitert das WLAN oder der VAP, läuft für rund zwei Minuten der offene Einrichtungs-AP `VUSION97-…`. Sein QR-Code führt zu **http://192.168.4.1/**. Die Einrichtungsseite zeigt den Grund für das Öffnen des Portals. Der AP ist bereits während des E-Paper-Refreshs erreichbar.

1. Mit `VUSION97-…` verbinden und die Portaladresse öffnen.
2. Den Namen des 2,4-GHz-WLANs und gegebenenfalls dessen Schlüssel eingeben.
3. Die LAN-Adresse des VAP eingeben, falls UDP-Erkennung nicht zur Verfügung steht. Für HTTP 80 genügt der Host. Bei einem anderen Port die Schreibweise `host:port` verwenden.
4. Abfrageintervall und Batterieeinstellungen prüfen und speichern. Der Tag prüft die Verbindung sofort.

Das Setup-WLAN hat selbst kein Passwort. Ein geschütztes Ziel-WLAN braucht seinen eigenen Schlüssel. Für einen echten Neustart den ESP32 komplett stromlos machen oder EN drücken. Bei USB-Versorgung reicht das Entfernen der Batterien allein nicht.

Der Tag meldet sich als **Imagotag VUSION 9.7 BWR GU111 - ESP** mit der OpenEPaperLink-ID `0200000000000097`. Die WLAN-MAC dient der Netzwerkdiagnose. Die Fallback-Adressen im Sketch sind Beispiele. Für das eigene Netz den VAP per UDP suchen lassen oder die tatsächliche Adresse im Portal eintragen.

Bei einem Firmware-Update ohne Löschen des Flashs bleiben WLAN-Einstellungen und Bildcache verfügbar. Beim ersten Check-in mit Firmware 0.2.5 übernimmt VAP 0.4.6 den neuen Anzeigenamen, wenn der Tag bisher einen Standardnamen hatte. Eigene Aliasse bleiben erhalten.

## Stromsparender Betrieb

- Der Standardtakt beträgt eine Minute. Im Portal sind 1 bis 720 Minuten einstellbar. Bei einer ermittelten Restladung unter 15 % gilt ein Mindestabstand von 240 Minuten.
- Der ESP32 liest die interne Temperatur gleich nach dem Aufwachen. Einen ungültigen ROM-Wert blendet er aus und versucht nach dem WLAN-Start eine zweite Messung. Die interne Messung eignet sich als Chip-Diagnosewert.
- Der Tag trennt WLAN vor dem Rendern, steuert das Panel nur während des Refreshs und weckt sich danach per RTC-Timer aus dem Deep Sleep. Der Firmware-Watchdog überwacht die Wachphase.
- Der Tag behält sein Bild lokal. Der Inhalt und die Warnsymbole werden bei Änderungen neu gezeichnet. Nach fünf ausgefallenen VAP-Check-ins zeigt das E-Paper links den Zeitpunkt des letzten Kontakts. Ein erfolgreicher Check-in setzt den Zähler zurück.

### Laufzeit abschätzen

Sechs CR2032 mit nominell 225 mAh bei 3 V liefern insgesamt rund 4,05 Wh. Bei angenommenen 70 % nutzbarer Energie ergibt ein Ziel von 1,5 Jahren etwa **0,216 mW Durchschnittsleistung** oder **72 µA bei 3 V**. Das Budget umfasst den kompletten Aufbau mit Regler, WLAN und Panel. Den Strom im Schlaf, die Energie pro Check-in und die Energie pro Refresh separat messen.

`Pmittel ≈ Pschlaf + Echeckin / Intervall + Erefresh × Refreshs pro Sekunde`

Die Schätzung setzt eine zum ESP32 passende Batterieversorgung voraus. Ein Messprotokoll der Laufzeit von 1,5 Jahren liegt für diesen Aufbau noch nicht vor.
