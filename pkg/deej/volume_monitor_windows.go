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
				activeApps := []string{}
				foregroundAudioApp := ""
				m.lock.Lock()
				for _, sessions := range m.m {
					for _, session := range sessions {
						volume := session.GetVolume()
						currentValues[session] = volume
						baseline, seen := lastReported[session]
						if !seen || !m.sessionMappedForLCD(session) {
							lastReported[session] = volume
						} else if meaningfulWindowsVolumeChange(baseline, volume) {
							changes = append(changes, LCDVolumeChange{
								SourceName: session.Key(),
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
						activeApps = append(activeApps, name)
						if _, isForeground := foreground[name]; isForeground {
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

				activeApp := foregroundAudioApp
				if activeApp == "" && len(activeApps) > 0 {
					sort.Strings(activeApps)
					activeApp = activeApps[0]
				}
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

func (m *sessionMap) sessionMappedForLCD(session Session) bool {
	if m.sessionMapped(session) {
		return true
	}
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
