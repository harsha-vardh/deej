//go:build windows
// +build windows

package deej

import (
	"testing"
	"time"
)

func TestSelectLCDVolumeChangePrefersMaster(t *testing.T) {
	now := time.Now()
	changes := []LCDVolumeChange{
		{SourceName: "brave.exe", Percent: 0.42, Delta: 0.12},
		{SourceName: "master", Percent: 0.68, Delta: 0.04},
	}

	change, masterChanged, display := selectLCDVolumeChange(changes, time.Time{}, now)
	if !display || !masterChanged || change.SourceName != "master" {
		t.Fatalf("expected master to win the batch, got %#v (master=%t display=%t)", change, masterChanged, display)
	}
}

func TestSelectLCDVolumeChangeSuppressesAppsAfterMaster(t *testing.T) {
	lastMaster := time.Now()
	change, masterChanged, display := selectLCDVolumeChange(
		[]LCDVolumeChange{{SourceName: "brave.exe", Percent: 0.42}},
		lastMaster,
		lastMaster.Add(500*time.Millisecond),
	)
	if display || masterChanged || change.SourceName != "" {
		t.Fatalf("expected app report to be suppressed after master change, got %#v (master=%t display=%t)", change, masterChanged, display)
	}

	change, masterChanged, display = selectLCDVolumeChange(
		[]LCDVolumeChange{{SourceName: "brave.exe", Percent: 0.42}},
		lastMaster,
		lastMaster.Add(time.Second),
	)
	if !display || masterChanged || change.SourceName != "brave.exe" {
		t.Fatalf("expected app report after master quiet period, got %#v (master=%t display=%t)", change, masterChanged, display)
	}
}

func TestLCDMediaTitleDoesNotShowSessionWithoutMetadataAsPlayback(t *testing.T) {
	title := lcdMediaTitle(lcdMediaInfo{
		Title:   "Wallpaper Engine",
		Playing: true,
	}, "")
	if title != "" {
		t.Fatalf("expected idle title when no metadata or foreground app is available, got %q", title)
	}
}

func TestLCDMediaTitleFallsBackToForegroundAudioApp(t *testing.T) {
	title := lcdMediaTitle(lcdMediaInfo{
		Title:   "Spotify",
		Playing: true,
	}, "brave.exe")
	if title != "BRAVE" {
		t.Fatalf("expected foreground audio app fallback, got %q", title)
	}
}

func TestLCDMediaTitleKeepsAvailableMediaMetadata(t *testing.T) {
	title := lcdMediaTitle(lcdMediaInfo{
		Title:       "Song - Artist",
		HasMetadata: true,
		Playing:     true,
	}, "brave.exe")
	if title != "Song - Artist" {
		t.Fatalf("expected media metadata title, got %q", title)
	}
}

func TestLCDMediaTitleIgnoresWallpaperEngineSession(t *testing.T) {
	title := lcdMediaTitle(lcdMediaInfo{
		Title:       "wallpaper64",
		AppName:     "wallpaper64.exe",
		HasMetadata: true,
		Playing:     true,
	}, "wallpaper64.exe")
	if title != "" {
		t.Fatalf("expected wallpaper engine to stay off the media screen, got %q", title)
	}
}
