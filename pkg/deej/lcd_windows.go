//go:build windows
// +build windows

package deej

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"go.uber.org/zap"
)

type lcdMediaInfo struct {
	Title       string `json:"title"`
	AppName     string `json:"appName"`
	Percent     int    `json:"percent"`
	HasProgress bool   `json:"hasProgress"`
	HasMetadata bool   `json:"hasMetadata"`
	Playing     bool   `json:"playing"`
}

func (sio *SerialIO) runLCDDisplay(logger *zap.SugaredLogger) {
	logger = logger.Named("lcd")
	mediaUpdates := make(chan lcdMediaInfo, 1)

	executable, err := os.Executable()
	if err != nil {
		logger.Warnw("Unable to locate executable for GSMTC helper", "error", err)
	}
	helperPath := filepath.Join(filepath.Dir(executable), "media-gsmtc.ps1")
	command := exec.Command("powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", helperPath)
	// The app is built as a GUI executable, but PowerShell otherwise opens its
	// own console window. Keep the long-running GSMTC helper completely hidden.
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	stdout, pipeErr := command.StdoutPipe()
	var mediaProcess *exec.Cmd
	if pipeErr == nil {
		if startErr := command.Start(); startErr != nil {
			logger.Warnw("Unable to start Windows media-session monitor", "path", helperPath, "error", startErr)
		} else {
			mediaProcess = command
			go readLCDMedia(logger, command, stdout, mediaUpdates)
		}
	} else {
		logger.Warnw("Unable to create GSMTC helper output pipe", "error", pipeErr)
	}

	_ = sio.writeLCDCommand("D|I")
	var latest lcdMediaInfo
	activeApp := ""
	volumeActive := false
	var lastMasterVolumeChange time.Time
	var inactivity *time.Timer
	var inactivityChannel <-chan time.Time
	resetInactivityTimer := func() {
		if inactivity == nil {
			inactivity = time.NewTimer(time.Second)
		} else {
			if !inactivity.Stop() {
				select {
				case <-inactivity.C:
				default:
				}
			}
			inactivity.Reset(time.Second)
		}
		inactivityChannel = inactivity.C
	}

	for {
		select {
		case changes := <-sio.lcdVolumeChanges:
			if len(changes) == 0 {
				continue
			}
			change, masterChanged, displayChange := selectLCDVolumeChange(changes, lastMasterVolumeChange, time.Now())
			if !displayChange {
				continue
			}
			if masterChanged {
				lastMasterVolumeChange = time.Now()
			}
			percent := int(change.Percent*100 + 0.5)
			if percent < 0 {
				percent = 0
			}
			if percent > 100 {
				percent = 100
			}
			if err := sio.writeLCDCommand(fmt.Sprintf("D|S|%d|%s", percent, lcdAudioSourceName(change.SourceName))); err != nil {
				logger.Debugw("Unable to update LCD for Windows volume change", "error", err)
			}
			volumeActive = true
			resetInactivityTimer()

		case update := <-mediaUpdates:
			latest = update
			if !volumeActive {
				sio.showLCDMedia(latest, activeApp)
			}

		case appName := <-sio.lcdActiveApp:
			activeApp = appName
			if !volumeActive {
				sio.showLCDMedia(latest, activeApp)
			}

		case <-inactivityChannel:
			volumeActive = false
			inactivityChannel = nil
			sio.showLCDMedia(latest, activeApp)

		case <-sio.displayStopChannel:
			if mediaProcess != nil && mediaProcess.Process != nil {
				_ = mediaProcess.Process.Kill()
			}
			return
		}
	}
}

// selectLCDVolumeChange keeps master-volume interaction labelled as master.
// Endpoint changes can arrive alongside session reports, so app reports are
// suppressed until one second after the latest master-volume change.
func selectLCDVolumeChange(changes []LCDVolumeChange, lastMasterChange, now time.Time) (LCDVolumeChange, bool, bool) {
	for _, change := range changes {
		if strings.EqualFold(strings.TrimSpace(change.SourceName), "master") {
			return change, true, true
		}
	}
	if len(changes) == 0 || (!lastMasterChange.IsZero() && now.Sub(lastMasterChange) < time.Second) {
		return LCDVolumeChange{}, false, false
	}
	return changes[0], false, true
}

func readLCDMedia(logger *zap.SugaredLogger, command *exec.Cmd, output io.ReadCloser, updates chan lcdMediaInfo) {
	defer output.Close()
	scanner := bufio.NewScanner(output)
	scanner.Buffer(make([]byte, 256), 4096)
	for scanner.Scan() {
		var info lcdMediaInfo
		if err := json.Unmarshal(scanner.Bytes(), &info); err != nil {
			logger.Debugw("Ignoring invalid GSMTC helper output", "error", err)
			continue
		}
		select {
		case updates <- info:
		default:
			select {
			case <-updates:
			default:
			}
			updates <- info
		}
	}
	if err := scanner.Err(); err != nil {
		logger.Warnw("Failed reading Windows media-session helper", "error", err)
	}
	if err := command.Wait(); err != nil {
		logger.Warnw("Windows media-session helper stopped", "error", err)
	}
}

func (sio *SerialIO) showLCDMedia(info lcdMediaInfo, activeApp string) {
	title := lcdMediaTitle(info, activeApp)
	if title == "" {
		_ = sio.writeLCDCommand("D|I")
		return
	}
	percent := -1
	if info.Playing && info.HasProgress {
		percent = info.Percent
		if percent < 0 {
			percent = 0
		}
		if percent > 100 {
			percent = 100
		}
	}
	_ = sio.writeLCDCommand(fmt.Sprintf("D|M|%d|%s", percent, lcdSafeText(title)))
}

func lcdMediaTitle(info lcdMediaInfo, activeApp string) string {
	if isWallpaperEngineProcess(info.AppName) {
		return ""
	}
	title := strings.TrimSpace(info.Title)
	// The helper also returns an app ID as title when GSMTC has no media
	// metadata. Do not show that as a playing item; use a foreground audio app
	// if available, otherwise let the LCD show its idle message.
	if !info.HasMetadata || !info.Playing || title == "" {
		title = strings.TrimSpace(activeApp)
		if title != "" {
			title = lcdAudioSourceName(title)
		}
	}
	return title
}

func lcdAudioSourceName(source string) string {
	name := strings.TrimSpace(source)
	lower := strings.ToLower(name)
	switch lower {
	case "master":
		return "MASTER VOLUME"
	case "mic":
		return "MICROPHONE"
	case "system":
		return "SYSTEM SOUNDS"
	case "deej.unmapped":
		return "UNMAPPED APPS"
	case "deej.current":
		return "ACTIVE APP"
	}
	if strings.HasSuffix(lower, ".exe") {
		name = name[:len(name)-4]
	}
	return strings.ToUpper(name)
}

func lcdSafeText(text string) string {
	clean := strings.Map(func(r rune) rune {
		if r < 32 || r > 126 || r == '|' {
			return ' '
		}
		return r
	}, text)
	if len(clean) > 78 {
		clean = clean[:78]
	}
	return clean
}
