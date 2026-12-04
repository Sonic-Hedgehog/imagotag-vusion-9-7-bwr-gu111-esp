# Hardware

Der Sketch `VUSION97_ESP` verwendet das Profil `eScreen_EPD_969` für das Dual-Controller-Panel des Imagotag VUSION 9.7 BWR GU111. Die Auflösung beträgt 960 × 672 Pixel. Jede Hälfte hat 480 × 672 Pixel und einen eigenen Chip-Select. Die Farbflächen werden als getrennte Schwarz- und Rot-Ebenen übertragen. Die weissen Flächen bleiben frei.

## GPIO-Belegung

Die Zahlen sind GPIO-Nummern auf dem MH ET LIVE ESP32 MiniKit. Die Pinbezeichnungen am Panelstecker hängen von dessen Adapter und Revision ab.

| Signal | GPIO | Hinweis |
|---|---:|---|
| SPI SCK | 18 | Standard-SPI des MiniKit |
| SPI MOSI | 23 | Standard-SPI des MiniKit |
| Master CS | 32 | Erster Controller, aktiv LOW |
| Slave CS | 15 | Zweiter Controller, aktiv LOW |
| D/C | 26 | Modus für Daten und Befehle |
| Reset | 25 | Panel-Reset |
| BUSY | 27 | Panelstatus |
| Panelversorgung | 17 | Open Drain, zieht den MOSFET-Steuereingang bei Zugriff auf Masse |
| Batterie-ADC | 34 | Ausschliesslich über den Spannungsteiler |
| GND | GND | Gemeinsame Masse von ESP32, Panel und Batterie-Messschaltung |

GPIO 17 ist ausserhalb der Paneltransaktion hochohmig. Die externe Pull-up-Schaltung am MOSFET hält die Versorgung dann aus. Ein Refresh lädt beide Ebenen für beide Controller, wartet auf BUSY und schaltet die Versorgung wieder ab. GPIO 15 ist beim klassischen ESP32 ein Strapping-Pin. Angeschlossene Schaltungen dürfen seinen Pegel beim Booten nicht unbeabsichtigt erzwingen.

## Batteriemessung

Bei einem Pack bis 6 V führt **BAT+ über 1 MΩ zu GPIO 34**. Von GPIO 34 gehen **330 kΩ und 100 nF parallel nach GND**. Die Firmware rechnet die ADC-Spannung mit dem Faktor `1330 / 330` auf die Packspannung zurück. Die Batteriespannung am ADC muss im zulässigen Eingangsbereich des ESP32 liegen. Die Speisung des MiniKit braucht einen zum Pack passenden Versorgungsweg.

Das Setup unterscheidet eine Zelle bzw. Parallelschaltung und zwei Zellen in Serie. Mit eingestellten Zellgrenzen lässt sich aus der Spannung eine grobe Prozentzahl ableiten. Die CR2032-Kapazitätsrechnung beschreibt die Energie, die der gesamte Aufbau verbrauchen darf. Der Strom während des WLAN-Starts und des Panel-Refreshs muss am vollständigen Aufbau gemessen werden.

## Displaytest

`VUSION97_Displaytest` zeigt auf beiden Hälften schwarze, rote und weisse Balken. Das Muster wird im Sketch erzeugt. Am seriellen Monitor mit 115200 Baud erscheint das Refresh-Ergebnis. Das Muster ist als Test des Voll-Refreshs gedacht. Ein zuverlässiger partieller BWR-Refresh ist für diesen Aufbau nicht verifiziert.

[Pervasive Displays · Treiber für grosse Panels](https://github.com/PervasiveDisplays/EPD_Driver_GU_large) · [ESP32-Datenblatt](https://documentation.espressif.com/esp32_datasheet_en.pdf)
