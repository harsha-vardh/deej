const int NUM_SLIDERS = 5;
const int analogInputs[NUM_SLIDERS] = {A0,A1,A2,A3,A4};
const int NUM_BUTTONS = 5;
const int buttonInputs[NUM_BUTTONS] = {2,3,4,5,6};

// The Uno uses A4/A5 for hardware I2C, but A4 is already a slider input.
// Keep all existing slider/button assignments and use a software-I2C bus
// for the LCD on D7 (SDA) and D8 (SCL).
const uint8_t LCD_SDA_PIN = 7;
const uint8_t LCD_SCL_PIN = 8;
const uint8_t LCD_I2C_ADDRESS = 0x27; // common PCF8574 address; some backpacks use 0x3F
const uint8_t LCD_BACKLIGHT = 0x08;
const uint8_t LCD_ENABLE = 0x04;
const uint8_t LCD_RS = 0x01;

char commandBuffer[96];
uint8_t commandLength = 0;
char displayMode = 'I';
char displayTitle[80] = "No media session";
char displaySlider[32] = "";
int displayPercent = -1;
bool displayNeedsFullRefresh = true;
bool titleRowNeedsFullRefresh = false;
unsigned long lastTitleScroll = 0;
uint8_t titleOffset = 0;
char previousRows[2][17] = {{0}, {0}};

// Five partial-fill glyphs let both LCD bars advance smoothly without using
// CGRAM slot 0, which is also the C string terminator.
const uint8_t PROGRESS_GLYPHS[5][8] = {
  {0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x10},
  {0x18, 0x18, 0x18, 0x18, 0x18, 0x18, 0x18, 0x18},
  {0x1C, 0x1C, 0x1C, 0x1C, 0x1C, 0x1C, 0x1C, 0x1C},
  {0x1E, 0x1E, 0x1E, 0x1E, 0x1E, 0x1E, 0x1E, 0x1E},
  {0x1F, 0x1F, 0x1F, 0x1F, 0x1F, 0x1F, 0x1F, 0x1F}
};

int analogSliderValues[NUM_SLIDERS];
int buttonValues[NUM_BUTTONS];

void setup() {
  for (int i = 0; i < NUM_SLIDERS; i++) {
    pinMode(analogInputs[i], INPUT);
  }

  for (int i = 0; i < NUM_BUTTONS; i++) {
    pinMode(buttonInputs[i], INPUT_PULLUP);
  }

  pinMode(LCD_SDA_PIN, OUTPUT);
  pinMode(LCD_SCL_PIN, OUTPUT);
  digitalWrite(LCD_SDA_PIN, HIGH);
  digitalWrite(LCD_SCL_PIN, HIGH);
  lcdBegin();
  drawDisplay();

  Serial.begin(9600);
}

void loop() {
  updateSliderValues();
  sendSliderValues(); // Actually send data (all the time)
  readDisplayCommands();
  drawDisplay();
//   printSliderValues(); // For debug
  delay(10);
}

void i2cDelay() { delayMicroseconds(5); }

void i2cStart() {
  pinMode(LCD_SDA_PIN, OUTPUT);
  digitalWrite(LCD_SDA_PIN, HIGH);
  digitalWrite(LCD_SCL_PIN, HIGH);
  i2cDelay();
  digitalWrite(LCD_SDA_PIN, LOW);
  i2cDelay();
  digitalWrite(LCD_SCL_PIN, LOW);
}

void i2cStop() {
  pinMode(LCD_SDA_PIN, OUTPUT);
  digitalWrite(LCD_SDA_PIN, LOW);
  digitalWrite(LCD_SCL_PIN, HIGH);
  i2cDelay();
  digitalWrite(LCD_SDA_PIN, HIGH);
  i2cDelay();
}

void i2cWrite(uint8_t value) {
  pinMode(LCD_SDA_PIN, OUTPUT);
  for (uint8_t bit = 0; bit < 8; bit++) {
    digitalWrite(LCD_SDA_PIN, (value & 0x80) ? HIGH : LOW);
    digitalWrite(LCD_SCL_PIN, HIGH);
    i2cDelay();
    digitalWrite(LCD_SCL_PIN, LOW);
    value <<= 1;
  }
  // Release SDA for the acknowledge bit.
  pinMode(LCD_SDA_PIN, INPUT_PULLUP);
  digitalWrite(LCD_SCL_PIN, HIGH);
  i2cDelay();
  digitalWrite(LCD_SCL_PIN, LOW);
  pinMode(LCD_SDA_PIN, OUTPUT);
}

void lcdExpanderWrite(uint8_t value) {
  i2cStart();
  i2cWrite(LCD_I2C_ADDRESS << 1);
  i2cWrite(value | LCD_BACKLIGHT);
  i2cStop();
}

void lcdPulse(uint8_t value) {
  lcdExpanderWrite(value | LCD_ENABLE);
  delayMicroseconds(1);
  lcdExpanderWrite(value & ~LCD_ENABLE);
  delayMicroseconds(50);
}

void lcdWrite4(uint8_t nibble, uint8_t mode) {
  uint8_t value = (nibble & 0xF0) | mode | LCD_BACKLIGHT;
  lcdExpanderWrite(value);
  lcdPulse(value);
}

void lcdSend(uint8_t value, uint8_t mode) {
  lcdWrite4(value & 0xF0, mode);
  lcdWrite4((value << 4) & 0xF0, mode);
}

void lcdCommand(uint8_t value) { lcdSend(value, 0); }
void lcdData(uint8_t value) { lcdSend(value, LCD_RS); }

void lcdBegin() {
  delay(50);
  lcdWrite4(0x30, 0); delay(5);
  lcdWrite4(0x30, 0); delayMicroseconds(150);
  lcdWrite4(0x30, 0);
  lcdWrite4(0x20, 0);
  lcdCommand(0x28); // 4-bit, 2 rows, 5x8 font
  lcdCommand(0x0C); // display on, cursor off
  lcdCommand(0x06); // increment cursor
  lcdCommand(0x01);
  delay(2);
  for (uint8_t glyph = 0; glyph < 5; glyph++) {
    lcdCommand(0x40 | ((glyph + 1) << 3));
    for (uint8_t row = 0; row < 8; row++) lcdData(PROGRESS_GLYPHS[glyph][row]);
  }
}

void lcdSetCursor(uint8_t column, uint8_t row) {
  lcdCommand((row == 0 ? 0x80 : 0xC0) + column);
}

void readDisplayCommands() {
  while (Serial.available()) {
    char c = (char)Serial.read();
    if (c == '\n') {
      commandBuffer[commandLength] = '\0';
      handleDisplayCommand(commandBuffer);
      commandLength = 0;
    } else if (c != '\r' && commandLength < sizeof(commandBuffer) - 1) {
      commandBuffer[commandLength++] = c;
    } else if (commandLength >= sizeof(commandBuffer) - 1) {
      commandLength = 0;
    }
  }
}

void handleDisplayCommand(char *command) {
  // PC -> Arduino protocol: D|I, D|M|percent|title, or D|S|percent|source.
  if (command[0] != 'D' || command[1] != '|') return;
  if (command[2] == 'I') {
    if (displayMode != 'I' || strcmp(displayTitle, "No media session") != 0) displayNeedsFullRefresh = true;
    displayMode = 'I';
    displayPercent = -1;
    strcpy(displayTitle, "No media session");
    titleOffset = 0;
    return;
  }
  if ((command[2] != 'M' && command[2] != 'S') || command[3] != '|') return;
  char *percentText = command + 4;
  char *separator = strchr(percentText, '|');
  if (separator == NULL) return;
  *separator = '\0';
  displayPercent = atoi(percentText);
  if (displayPercent > 100) displayPercent = 100;
  if (displayPercent < -1) displayPercent = -1;
  char previousMode = displayMode;
  displayMode = command[2];
  char *text = separator + 1;
  char *destination = displayMode == 'S' ? displaySlider : displayTitle;
  size_t capacity = displayMode == 'S' ? sizeof(displaySlider) : sizeof(displayTitle);
  bool modeChanged = previousMode != displayMode;
  bool textChanged = strcmp(destination, text) != 0;
  if (modeChanged || textChanged) displayNeedsFullRefresh = true;
  strncpy(destination, text, capacity - 1);
  destination[capacity - 1] = '\0';
  // The LCD ROM is ASCII. Replace non-ASCII bytes with spaces.
  for (char *p = destination; *p; p++) if ((uint8_t)*p < 32 || (uint8_t)*p > 126) *p = ' ';
  if (displayMode == 'S') {
    // Master has a fixed 13-character label. Do not let any trailing bytes in
    // a malformed/stale serial frame occupy the final LCD columns.
    const char masterLabel[] = "MASTER VOLUME";
    if (strncmp(displaySlider, masterLabel, sizeof(masterLabel) - 1) == 0) {
      displaySlider[sizeof(masterLabel) - 1] = '\0';
    }
    // Clear the unused tail on the physical LCD as well as in our shadow row.
    // This prevents stale characters from a longer media title remaining next
    // to a short source name such as "MASTER VOLUME".
    uint8_t sourceLength = strlen(displaySlider);
    if (sourceLength < 16) {
      lcdSetCursor(sourceLength, 0);
      for (uint8_t column = sourceLength; column < 16; column++) {
        lcdData(' ');
        previousRows[0][column] = ' ';
      }
    }
  }
  if (displayMode == 'M' && textChanged) {
    titleOffset = 0;
    lastTitleScroll = millis();
  }
}

void drawRow(uint8_t row, const char *text) {
  char padded[17];
  for (uint8_t i = 0; i < 16; i++) padded[i] = text[i] ? text[i] : ' ';
  padded[16] = '\0';
  uint8_t column = 0;
  while (column < 16) {
    if (previousRows[row][column] == padded[column]) {
      column++;
      continue;
    }

    lcdSetCursor(column, row);
    while (column < 16 && previousRows[row][column] != padded[column]) {
      lcdData(padded[column]);
      previousRows[row][column] = padded[column];
      column++;
    }
  }
}

void drawDisplay() {
  char row1[17];
  char row2[17];
  if (displayMode == 'S') {
    memset(row1, ' ', 16);
    size_t sourceLength = strlen(displaySlider);
    if (sourceLength > 16) sourceLength = 16;
    memcpy(row1, displaySlider, sourceLength);
    row1[16] = '\0';
    int percent = displayPercent < 0 ? 0 : displayPercent;
    int filledUnits = (percent * 50) / 100;
    row2[0] = '[';
    for (int i = 0; i < 10; i++) {
      int cellFill = filledUnits - (i * 5);
      if (cellFill >= 5) row2[i + 1] = 5;
      else if (cellFill > 0) row2[i + 1] = cellFill;
      else row2[i + 1] = '-';
    }
    row2[11] = ']';
    snprintf(row2 + 12, sizeof(row2) - 12, "%3d%%", percent);
  } else if (displayMode == 'I') {
    strcpy(row1, "No media session");
    strcpy(row2, "                ");
  } else {
    size_t titleLength = strlen(displayTitle);
    if (titleLength <= 16) snprintf(row1, sizeof(row1), "%.16s", displayTitle);
    else {
      unsigned long now = millis();
      if (now - lastTitleScroll >= 900) {
        lastTitleScroll = now;
        titleOffset = (titleOffset + 1) % (titleLength + 3);
        titleRowNeedsFullRefresh = true;
      }
      for (int i = 0; i < 16; i++) {
        size_t at = (titleOffset + i) % (titleLength + 3);
        row1[i] = at >= titleLength ? ' ' : displayTitle[at];
      }
      row1[16] = '\0';
    }
    if (displayPercent < 0) strcpy(row2, "[No progress]   ");
    else {
      int filledUnits = (displayPercent * 70) / 100;
      row2[0] = '[';
      for (int i = 0; i < 14; i++) {
        int cellFill = filledUnits - (i * 5);
        if (cellFill >= 5) row2[i + 1] = 5;
        else if (cellFill > 0) row2[i + 1] = cellFill;
        else row2[i + 1] = '-';
      }
      row2[15] = ']';
      row2[16] = '\0';
    }
  }
  if (displayNeedsFullRefresh) {
    for (uint8_t column = 0; column < 16; column++) {
      char first = row1[column] ? row1[column] : ' ';
      char second = row2[column] ? row2[column] : ' ';
      lcdSetCursor(column, 0);
      lcdData(first);
      lcdSetCursor(column, 1);
      lcdData(second);
      previousRows[0][column] = first;
      previousRows[1][column] = second;
    }
    displayNeedsFullRefresh = false;
    titleRowNeedsFullRefresh = false;
  } else {
    if (titleRowNeedsFullRefresh) {
      lcdSetCursor(0, 0);
      for (uint8_t column = 0; column < 16; column++) {
        char value = row1[column] ? row1[column] : ' ';
        lcdData(value);
        previousRows[0][column] = value;
      }
      titleRowNeedsFullRefresh = false;
    } else {
      drawRow(0, row1);
    }
    drawRow(1, row2);
  }
}

void updateSliderValues() {
  for (int i = 0; i < NUM_SLIDERS; i++) {
    analogSliderValues[i] = analogRead(analogInputs[i]);
  }
  for (int i = 0; i < NUM_BUTTONS; i++) {
    buttonValues[i] = digitalRead(buttonInputs[i]);
  }
}

void sendSliderValues() {
  String builtString = String("");

  for (int i = 0; i < NUM_SLIDERS; i++) {
    builtString += "s";
    builtString += String((int)analogSliderValues[i]);

    if (i < NUM_SLIDERS - 1) {
      builtString += String("|");
    }
  }

  if(NUM_BUTTONS > 0){
    builtString += String("|");
  }

  for (int i = 0; i < NUM_BUTTONS; i++) {
    builtString += "b";
    builtString += String((int)buttonValues[i]);

    if (i < NUM_BUTTONS - 1) {
      builtString += String("|");
    }
  }

  Serial.println(builtString);
}

void printSliderValues() {
  for (int i = 0; i < NUM_SLIDERS; i++) {
    String printedString = String("Slider #") + String(i + 1) + String(": ") + String(analogSliderValues[i]) + String(" mV");
    Serial.write(printedString.c_str());

    if (i < NUM_SLIDERS - 1) {
      Serial.write(" | ");
    } else {
      Serial.write("\n");
    }
  }
}
