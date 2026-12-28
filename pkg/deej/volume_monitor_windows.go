//go:build windows
// +build windows

package deej

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/omriharel/deej/pkg/deej/util"
)

const (
	windowsVolumePollInterval = 250 * time.Millisecond
	// The LCD renders whole percentages, so half a percentage point is enough
	// to detect the next visible value without reacting to tiny float jitter.
	windowsVolumeChangeFloor  = 0.005
	windowsSessionRefreshTick = time.Second
)

func meaningfulWindowsVolumeChange(previous, current float32) bool {
	return math.Abs(float64(current-previous)) >= windowsVolumeChangeFloor
}

func (m *sessionMap) setupAudioVolumeMonitoring() {
	go func() {
		volumeTicker := time.NewTicker(windowsVolumePollInterval)
		refreshTicker := time.NewTicker(windowsSessionRefreshTick)
		defer volumeTicker.Stop()
		defer refreshTicker.Stop()

		lastReported := make(map[Session]float32)
		currentApp := ""
		for {
			select {
			case <-refreshTicker.C:
				// refreshSessions itself enforces the existing five-second floor.
				m.refreshSessions(false)

			case <-volumeTicker.C:
				foregroundNames, _ := util.GetCurrentWindowProcessNames()
				foreground := make(map[string]struct{}, len(foregroundNames))
				for _, name := range foregroundNames {
					foreground[strings.ToLower(name)] = struct{}{}
				}

				currentValues := make(map[Session]float32)
				changes := []LCDVolumeChange{}
				foregroundAudioApp := ""
				hasUnmappedTarget := m.hasUnmappedSliderTarget()
				m.lock.Lock()
				for _, sessions := range m.m {
					for _, session := range sessions {
						volume := session.GetVolume()
						currentValues[session] = volume
						baseline, seen := lastReported[session]
						if !seen || !m.sessionMappedForLCD(session) {
							lastReported[session] = volume
						} else if meaningfulWindowsVolumeChange(baseline, volume) {
							sourceName := session.Key()
							if _, isAppSession := session.(*wcaSession); isAppSession && hasUnmappedTarget && !m.sessionMapped(session) {
								// deej.unmapped controls a group of app sessions. Do
								// not attribute a group adjustment to whichever app
								// happens to sort first (for example, a wallpaper app).
								sourceName = "deej.unmapped"
							}
							changes = append(changes, LCDVolumeChange{
								SourceName: sourceName,
								Percent:    volume,
								Delta:      float32(math.Abs(float64(volume - baseline))),
							})
							lastReported[session] = volume
						}

						appSession, ok := session.(*wcaSession)
						if !ok {
							continue
						}
						var state uint32
						if err := appSession.control.GetState(&state); err != nil || state != 1 {
							continue
						}
						name := strings.ToLower(appSession.processName)
						if _, isForeground := foreground[name]; isForeground && !isWallpaperEngineProcess(name) {
							foregroundAudioApp = name
						}
					}
				}
				m.lock.Unlock()

				for session := range lastReported {
					if _, stillPresent := currentValues[session]; !stillPresent {
						delete(lastReported, session)
					}
				}

				// Do not choose an arbitrary active session when no foreground
				// process matches. Background apps that retain an idle audio
				// session (for example, wallpaper software) are not the user's
				// current audio source and should not replace media information.
				activeApp := foregroundAudioApp
				if activeApp != currentApp {
					currentApp = activeApp
					m.deej.serial.updateLCDActiveApp(activeApp)
				}

				if len(changes) > 0 {
					sort.Slice(changes, func(i, j int) bool {
						if changes[i].Delta == changes[j].Delta {
							return changes[i].SourceName < changes[j].SourceName
						}
						return changes[i].Delta > changes[j].Delta
					})
					m.deej.serial.reportLCDVolumeChanges(changes)
				}
			}
		}
	}()
}

// Wallpaper Engine can keep an active Windows audio session for live
// wallpapers even when there is no media to display. Keep its volume included
// in deej.unmapped, but don't use it as the LCD's current-media fallback.
func isWallpaperEngineProcess(processName string) bool {
	name := strings.ToLower(strings.TrimSpace(processName))
	name = strings.TrimSuffix(name, ".exe")
	return name == "wallpaper64" || name == "wallpaper32"
}

func (m *sessionMap) sessionMappedForLCD(session Session) bool {
	if m.sessionMapped(session) {
		return true
	}
	return m.hasDynamicSliderMapping()
}

func (m *sessionMap) hasDynamicSliderMapping() bool {
	hasDynamicMapping := false
	m.deej.config.SliderMapping.iterate(func(_ int, targets []string) {
		for _, target := range targets {
			lower := strings.ToLower(target)
			if lower == "deej.unmapped" || lower == "deej.current" {
				hasDynamicMapping = true
			}
		}
	})
	return hasDynamicMapping
}

func (m *sessionMap) hasUnmappedSliderTarget() bool {
	hasUnmapped := false
	m.deej.config.SliderMapping.iterate(func(_ int, targets []string) {
		for _, target := range targets {
			if strings.EqualFold(strings.TrimSpace(target), "deej.unmapped") {
				hasUnmapped = true
				return
			}
		}
	})
	return hasUnmapped
}
