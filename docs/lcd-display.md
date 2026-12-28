# 16x2 I2C LCD display

The display uses the existing USB serial connection. The Arduino continues to
send its normal slider/button records; the PC sends display records in the
opposite direction. Buttons continue to trigger their configured keyboard
shortcuts; LCD modes are driven by media information and Windows volume changes.

## Wiring for this Arduino Uno build

Use a 16x2 HD44780-compatible LCD with a PCF8574 I2C backpack:

| LCD backpack | Arduino Uno |
| --- | --- |
| VCC | 5V |
| GND | GND |
| SDA | D7 |
| SCL | D8 |

This firmware bit-bangs I2C on D7/D8 so the current five slider inputs A0–A4
and buttons D2–D6 remain unchanged. Do not connect this backpack to A4/A5 for
this sketch. Most backpacks include I2C pull-up resistors. Use a common ground.

The sketch defaults to address `0x27`. Some PCF8574 backpacks use `0x3F`;
change `LCD_I2C_ADDRESS` near the top of the `.ino` file to match the address
reported by an I2C scanner. The backpack must use the common PCF8574 mapping
P0=RS, P1=RW, P2=Enable, P3=backlight, P4–P7=D4–D7. No Arduino library is
required by this firmware.

## Install and run

1. Open `arduino/deej-5-sliders-vanilla/deej-5-sliders-vanilla.ino` in Arduino
   IDE, select **Arduino Uno**, select the board's port, and upload the sketch.
2. Close Arduino Serial Monitor so it does not hold the port open.
3. Keep `config.yaml` beside the PC executable and set `com_port` to the Uno's
   port. Keep `media-gsmtc.ps1` beside the executable too.
4. Build the Go app from the project root with `go build
   -o deej-slider.exe ./pkg/deej/cmd`, or use the Windows build script. Run
   `deej-slider.exe` from that directory. The project already has its Go module
   dependencies; this feature adds no Go or Arduino package dependency.

The Windows media monitor uses built-in Windows PowerShell and Global System
Media Transport Controls (GSMTC). It checks all published sessions every 500 ms,
prefers a playing session, and then prefers Windows' current session. It reads
title/artist and the session timeline. While playing, it advances position from
successive samples when an app leaves its timeline position stale. Paused media
stays stationary, and large position jumps are treated as seeks or track changes.
It only shows progress when the session provides a positive duration. If media
metadata is unavailable, the Windows audio-session application name is used.
The app does not infer progress from audio output.

Deej continues using physical slider readings for its original audio-control
path. LCD volume mode is triggered separately by observed Windows Core Audio
session changes. The monitor checks session volumes every 250 ms and only
reports a cumulative change of at least 0.5 percentage points. It refreshes the
audio-session list using Deej's existing five-second minimum refresh interval.
The LCD shows the session's actual Windows volume and returns to media/app
information one second after the last meaningful Windows volume change.
Changes made through `deej.unmapped` are labeled `UNMAPPED APPS` instead of
being attributed to an arbitrary background session.

## Display protocol

Firmware receives these newline-terminated records from the PC:

```text
D|I
D|M|percent|title
D|M|-1|title
D|S|percent|audio target
```

`-1` means the media session has no usable duration. Firmware scrolls titles
longer than 16 characters, uses five partial-fill custom characters for a
70-step media bar and 50-step volume bar, and only rewrites LCD cells whose
contents changed.

## Verification checklist

- Confirm the normal Arduino serial stream still contains the expected five
  slider and five button fields at 9600 baud.
- Test all five mapped slider targets and confirm Windows changes the mapped
  audio session. The LCD percentage should match that session's Windows volume.
- Confirm that small analog fluctuations do not switch the display and that it
  returns to media/app mode one second after the final meaningful volume change.
- Test playing, pausing, stopping, and switching between Spotify and browser
  media. Browser support depends on the browser publishing a GSMTC session.
- If the LCD is blank, check 5V/GND, D7/D8, backpack address (`0x27`/`0x3F`),
  and the backpack's PCF8574-to-LCD pin mapping.
