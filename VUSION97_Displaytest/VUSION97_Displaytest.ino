#include "../VUSION97_ESP/EPD_Driver.cpp"
#include "../VUSION97_ESP/StatusScreen.h"

constexpr unsigned rows = 672;
constexpr unsigned rowBytes = 480 / 8;
static uint8_t planeData[rows * rowBytes];

const uint8_t* testPlane(void*, uint8_t plane)
{
  const bool secondHalf = plane >= 2;
  const bool redPlane = (plane & 1) != 0;
  for (unsigned y = 0; y < rows; ++y)
  {
    for (unsigned x = 0; x < rowBytes; ++x)
    {
      const bool border = y < 4 || y >= rows - 4 || x == 0 || x == rowBytes - 1;
      const bool bar = x >= 4 && x < rowBytes - 4 && (y < 216 || (y >= 232 && y < 440));
      const bool redBar = (y < 216) == secondHalf;
      const bool ink = redPlane ? bar && redBar : border || (bar && !redBar);
      planeData[y * rowBytes + x] = ink ? 0xff : 0x00;
    }
  }
  return planeData;
}

void setup()
{
  Serial.begin(115200);
  EPD_Driver panel(eScreen_EPD_969, boardESP32DevKitC_EXT3, powerPin);
  Serial.printf("%s / BWR-Test beider Controller\n", tagName);
  const bool shown = panel.globalUpdate(testPlane, nullptr);
  Serial.println(shown ? "Refresh abgeschlossen." : "Refresh fehlgeschlagen. BUSY und Versorgung pruefen.");
}

void loop() {}
