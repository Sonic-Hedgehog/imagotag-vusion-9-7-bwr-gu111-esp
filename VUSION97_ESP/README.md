# Imagotag VUSION 9.7 BWR GU111 - ESP

Der Arduino-Sketch `VUSION97_ESP.ino` läuft auf dem **MH ET LIVE ESP32MiniKit**.
Firmware 0.2.5 wurde mit Arduino-ESP32 3.0.7 und Adafruit GFX 1.11.11 gebaut.
GPIO 17 bleibt der Open-Drain-Ausgang für die aktive LOW-Panelversorgung.

## Einrichten und bedienen

- Nach dem Einschalten prüft der ESP32 zuerst das gespeicherte WLAN und
  danach den VAP mit einem regulären Check-in. Ist eines davon unerreichbar,
  öffnet er für bis zu zwei Minuten das **offene** WLAN `VUSION97-…`. Der
  Grund steht auf dem E-Paper und im Portal unter http://192.168.4.1.
  Nach dem Speichern prüft der ESP32 die neue Verbindung sofort.
  Ein geschütztes Heim-WLAN benötigt dort seinen eigenen Schlüssel.
- Für einen Neustart die Stromversorgung vollständig trennen. Falls der ESP32
  über USB versorgt wird, auch USB abziehen oder die Reset-Taste drücken.
  Ein laufender VAP-Ausfall öffnet bei Timer-Weckvorgängen kein neues Portal.
- Der Tag meldet sich als **Imagotag VUSION 9.7 BWR GU111 - ESP**. Die Statusseite zeigt die
  OpenEPaperLink-ID **0200000000000097**, die davon
  verschiedene WLAN-MAC des ESP32, Firmwareversion, Netzwerk, IP,
  VAP-Adresse, Spannung bzw. geschätzte Prozent und letzten VAP-Kontakt.
  Ein normaler Check-in übernimmt die Zeit vom VAP und zeigt Schweizer Ortszeit an.
- Der Tag liest die interne ESP32-Chiptemperatur nach dem Aufwachen vor
  dem WLAN-Start. Falls der Sensor einen ungültigen Wert liefert, misst
  die Firmware nach dem Verbindungsaufbau erneut. Beim Check-in meldet
  der Tag die Temperatur, den WLAN-RSSI, den Weckgrund und das
  Abfrageintervall für Home Assistant.
- Die Firmware behält den letzten gelieferten Bildstand im LittleFS. Die
  Batterieanzeige bleibt beim Foto sichtbar. Unter 15 % erscheint das
  leere Batteriesymbol rot. Nach fünf aufeinanderfolgenden Abfragezyklen
  ohne VAP-Kontakt erscheint links das rote Antennensymbol mit Datum und
  Uhrzeit des letzten Kontakts. Ein erfolgreicher Kontakt setzt den Zähler zurück.
  Die Anzeigen werden erst bei einem Check-in aktualisiert.
- Die automatische Erkennung läuft über UDP 37020. Als Ersatz verwendet die
  Firmware im IoT-Netz **10.42.43.152**, sonst **192.168.10.152**, jeweils über
  den HTTP-Standardport. Beim Wechsel ins IoT-Netz übernimmt der Tag für
  diesen VAP die neue Adresse. Andere VAP-Adressen lassen sich bei der
  Einrichtung angeben.

## Schlafmodus und Laufzeit

Zwischen Check-ins ist nur der RTC-Wecktimer als Weckquelle aktiv. Die
Firmware verwendet keinen ULP und keine Anwendungsdaten im RTC-Speicher.
Die RTC-Peripherie und der RTC-SLOW-Speicher bleiben auf der automatischen
Einstellung des ESP-IDF. WLAN
wird vor dem E-Paper-Refresh beendet. Bild-, Warnungs- und Statuswechsel
werden nur bei einer Änderung neu aufgebaut. Ohne WLAN-Konfiguration
schläft das Gerät nach dem Einrichtungsfenster bis zum Neustart.
Mit Konfiguration beträgt der Standardtakt **eine Minute**. Im Setup sind
1 bis 720 Minuten einstellbar. Ein gespeicherter Wert von 240 Minuten aus
der vorherigen Firmware wird beim Upgrade einmalig auf eine Minute gesetzt.
Der RTC-Timer zieht die bereits verstrichene Wachzeit vom Abfragetakt ab.
Der eingestellte Takt gilt auch bei einem Ausfall des WLANs oder des VAPs.
Unter 15 % Batterie beträgt er mindestens 240 Minuten. Der Watchdog
überwacht den Wachzyklus und kann ihn bei einer Blockade neu starten.

Sechs CR2032 mit 225 mAh und 3 V pro Zelle ergeben nominell 4,05 Wh.
Bei angenommenen 70 % nutzbarer Kapazität und einem Ziel von 1,5 Jahren
bleiben etwa **0,216 mW** Durchschnittsleistung, entsprechend **72 µA**
bei 3 V. Die Rechnung umfasst die Versorgung, WLAN-Check-ins und
Panel-Refreshs. Strom und Spannungseinbruch beim Senden müssen am
Batterieeingang des kompletten Aufbaus gemessen werden.

## Batteriespannung

Für einen Batteriepack bis 6 V: BAT+ über **1 MΩ** zu GPIO 34, von GPIO 34
über **330 kΩ** und parallel **100 nF** zur gemeinsamen Masse. BAT+ nicht
direkt an den ADC anschliessen. Diese Verbindung dient der Messung. Das
MiniKit muss über einen für den Batteriepack passenden Versorgungsweg
betrieben werden. Der Teiler zieht bei 3 V etwa 2,3 µA, bei 6 V etwa 4,5 µA.

Im Setup die Anzahl der CR2032- oder CR2450-Zellen **in Serie** angeben und die
Spannungsgrenzen pro Zelle an den Aufbau anpassen. Die lineare Berechnung
zwischen den Grenzen ist eine Schätzung. Bei unbekannter Zellzahl wird
die gemessene Spannung angezeigt und die 15-%-Warnung bleibt inaktiv.
Bei einem unplausiblen ADC-Wert bleibt die Batteriespannung in der
Originaloberfläche ausgeblendet. Den Rohmesswert an GPIO 34 liefert
`/device/status` als `batteryAdcMv`.
