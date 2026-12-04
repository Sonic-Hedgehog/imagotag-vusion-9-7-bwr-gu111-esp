#include "StatusScreen.h"
#include "EPD_Driver.h"
#include "SetupQr.h"

#include <Adafruit_GFX.h>

namespace
{
enum Ink : uint16_t { white, black, red };
static uint8_t planeBuffer[planeBytes];

class Canvas : public Adafruit_GFX
{
  const uint8_t plane;

public:
  explicit Canvas(uint8_t planeIndex) : Adafruit_GFX(panelWidth, panelHeight), plane(planeIndex)
  {
    setTextWrap(false);
  }

  void drawPixel(int16_t x, int16_t y, uint16_t ink) override
  {
    if (x < 0 || y < 0 || x >= width() || y >= height()) return;
    if (x / 480 != plane / 2) return;
    const size_t offset = y * 60 + (x % 480) / 8;
    const uint8_t bit = 0x80 >> (x % 8);
    uint8_t& data = planeBuffer[offset];
    data = (data & ~bit) | (ink == (plane % 2 ? red : black) ? bit : 0);
  }

  void label(int x, int y, uint8_t size, Ink ink, const String& text)
  {
    setCursor(x, y);
    setTextColor(ink);
    setTextSize(size);
    print(text);
  }
};

String batteryText(const StatusInfo& info)
{
  if (!info.millivolts) return "--";
  if (info.percent < 0) return String(info.millivolts) + "mV";
  return String(info.percent) + "%";
}

void badges(Canvas& page, const StatusInfo& info)
{
  const bool low = info.percent >= 0 && info.percent < 15;
  const Ink batteryInk = low ? red : black;
  page.fillRoundRect(833, 630, 112, 28, 4, white);
  page.drawRoundRect(841, 636, 29, 15, 3, batteryInk);
  page.fillRect(870, 640, 3, 7, batteryInk);
  if (info.percent > 0 && !low)
    page.fillRect(844, 639, max(1, (23 * info.percent) / 100), 9, black);
  page.label(878, 640, 1, batteryInk, batteryText(info));

  if (info.offline)
  {
    page.fillRoundRect(15, 621, 172, 37, 4, white);
    page.drawLine(30, 650, 30, 638, red);
    page.drawTriangle(24, 632, 36, 632, 30, 639, red);
    page.drawLine(23, 629, 37, 644, red);
    page.label(46, 625, 2, red, "VAP offline");
    page.label(46, 645, 1, black, info.lastSeen.isEmpty() ? "Kein Kontakt" : info.lastSeen);
  }
}

void brackets(Canvas& page, int x, int y, int width, int height)
{
  for (const int edge : {x, x + width - 7})
    page.fillRect(edge, y, 7, height, red);
  for (const int edge : {y, y + height - 7})
  {
    page.fillRect(x, edge, 26, 7, red);
    page.fillRect(x + width - 26, edge, 26, 7, red);
  }
}

void paintStatus(Canvas& page, const StatusInfo& info, const char* title,
                 const char* instruction, const char* setupSSID)
{
  page.drawRect(14, 14, 932, 606, black);
  page.label(37, 37, 3, red, tagName);
  page.label(785, 42, 2, red, "960 x 672");
  page.drawFastHLine(37, 76, 886, black);
  brackets(page, 178, 101, 604, 300);
  if (setupSSID)
  {
    const String reason(instruction);
    page.label((960 - reason.length() * 12) / 2, 115, 2, red, reason);
    for (int y = 0; y < setupQrSize; ++y)
      for (int x = 0; x < setupQrSize; ++x)
        if (setupQrRows[y] & (1UL << (setupQrSize - 1 - x)))
          page.fillRect(415 + x * 5, 140 + y * 5, 5, 5, black);
    page.label(349, 291, 2, black, "http://192.168.4.1");
    page.label(273, 331, 2, black, String("Mit ") + setupSSID + " verbinden");
    page.label(285, 359, 2, red, "Offenes Setup-WLAN / 2 Minuten");
  }
  else
  {
    const String heading(title);
    page.label((960 - heading.length() * 24) / 2, 176, 4, black, heading);
    page.label(384, 250, 2, black, oeplMAC);
    page.label(296, 310, 2, red, instruction);
  }
  page.drawFastHLine(37, 426, 886, black);
  page.label(46, 452, 2, black, String("Firmware   ") + firmwareVersion);
  page.label(46, 484, 2, black, String("OEPL-MAC   ") + oeplMAC);
  page.label(46, 516, 2, black, "WLAN-MAC   " + info.wifiMAC);
  page.label(46, 548, 2, black, "WLAN       " + info.wifi.substring(0, 25));
  page.label(510, 452, 2, black, "IP      " + info.ip);
  page.label(510, 484, 2, black, "VAP     " + info.vap.substring(0, 25));
  page.label(510, 516, 2, black, "BATT    " + batteryText(info));
  page.label(510, 548, 2, black, "KONTAKT " + (info.lastSeen.isEmpty() ? String("--") : info.lastSeen));
}

struct PageSource
{
  const StatusInfo& info;
  const char* title = nullptr;
  const char* instruction = nullptr;
  const char* setupSSID = nullptr;
  File* image = nullptr;
};

const uint8_t* loadPlane(void* context, uint8_t plane)
{
  auto& source = *static_cast<PageSource*>(context);
  Canvas page(plane);
  if (source.image)
  {
    if (source.image->read(planeBuffer, planeBytes) != planeBytes) return nullptr;
  }
  else
  {
    memset(planeBuffer, 0, sizeof(planeBuffer));
    paintStatus(page, source.info, source.title, source.instruction, source.setupSSID);
  }
  badges(page, source.info);
  return planeBuffer;
}

bool refresh(PageSource& source)
{
  EPD_Driver epd(eScreen_EPD_969, boardESP32DevKitC_EXT3, powerPin);
  return epd.globalUpdate(loadPlane, &source);
}
}

bool showStatus(const StatusInfo& info, const char* title, const char* instruction, const char* setupSSID)
{
  PageSource source{info, title, instruction, setupSSID};
  return refresh(source);
}

bool showImage(File& file, const StatusInfo& info)
{
  PageSource source{info, nullptr, nullptr, nullptr, &file};
  return refresh(source);
}
