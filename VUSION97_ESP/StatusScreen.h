#pragma once

#include <Arduino.h>
#include <FS.h>

constexpr char firmwareVersion[] = "0.2.4-busy";
constexpr char tagName[] = "Imagotag VUSION 9.7 BWR GU111 - ESP";
constexpr char oeplMAC[] = "0200000000000097";
constexpr uint8_t powerPin = 17;
constexpr size_t panelWidth = 960;
constexpr size_t panelHeight = 672;
constexpr size_t planeBytes = (panelWidth / 16) * panelHeight;

struct StatusInfo
{
  String wifiMAC;
  String wifi;
  String ip;
  String vap;
  String lastSeen;
  unsigned batteryAdcMv = 0;
  int millivolts = 0;
  int percent = -1;
  bool offline = true;
};

bool showStatus(const StatusInfo& info, const char* title, const char* instruction,
                const char* setupSSID = nullptr);
bool showImage(File& file, const StatusInfo& info);
