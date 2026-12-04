# Home Assistant

Die OpenEPaperLink-Integration in HACS installieren. In Home Assistant unter **Einstellungen → Geräte & Dienste** OpenEPaperLink hinzufügen und den VAP-Host eintragen. Der Home-Assistant-Server muss den VAP-HTTP-Port selbst erreichen können. Bei HTTP 80 genügt die IP-Adresse. Die Portfreigabe auf das gewünschte LAN bzw. die IP des Home-Assistant-Servers beschränken.

```shell
# Aus der gleichen Netzwerkumgebung wie Home Assistant
curl -v --max-time 5 http://192.168.1.50/
```

Die Integration lädt die Tag-Liste über `/get_db` und empfängt Änderungen über `/ws`. Der WLAN-Tag erscheint nach einem erfolgreichen Check-in. Der integrierte Temperatursensor liefert einen Chip-Diagnosewert. Die nächste Anmeldung ergibt sich im VAP aus dem vom ESP32 gemeldeten Takt. Inhaltsmodus, Warteschlange und nächstes Bild-Update bestimmt der Original-AP.

| Entität | Quelle |
|---|---|
| Temperatur, RSSI, Weckgrund | Messwert bzw. Status des ESP32 |
| Letzter Kontakt, nächste Anmeldung | Tatsächlicher Check-in und vom Tag gemeldetes Intervall |
| Inhaltsmodus, nächstes Update, Updatezähler | OpenEPaperLink-AP |
| Batterie | Gültige Packspannung vom ESP32. Die Integration schätzt daraus den Prozentwert |

Mehrere Sensoren sind im HACS-Code standardmässig deaktiviert. Beim Gerät **Imagotag VUSION 9.7 BWR GU111 - ESP** können unter **Deaktivierte Entitäten** etwa Inhaltsmodus, letzte und nächste Anmeldung sowie nächstes Update aktiviert werden. Der ADC-Rohwert und der auf dem Tag geschätzte Batterieprozentsatz stehen beim letzten Check-in unter `/device/status`. Ein RF-LQI wird vom WLAN-Tag nicht gemessen.

Für Bildinhalte die OpenEPaperLink-Aktion `open_epaper_link.drawcustom` verwenden. Das Bild bleibt bis zum nächsten Check-in in der Warteschlange. Die Tag-Firmware unterstützt lokale Statusanzeigen, BWR-Bildabruf und Telemetrie. Funkfunktionen wie NFC, BLE und OTA für OEPL-Funktags benötigen andere Hardware und Firmware.

[Offizielle HACS-Integration](https://github.com/OpenEPaperLink/Home_Assistant_Integration) · [Entitäten in Home Assistant aktivieren](https://www.home-assistant.io/docs/configuration/customizing-entities/#disabling-or-enabling-an-entity)
