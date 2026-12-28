//go:build windows
// +build windows

package deej

import "testing"

func TestMeaningfulWindowsVolumeChangeFiltersSmallFluctuations(t *testing.T) {
	if meaningfulWindowsVolumeChange(0.50, 0.504) {
		t.Fatal("0.4-point change should be filtered")
	}
	if !meaningfulWindowsVolumeChange(0.50, 0.506) {
		t.Fatal("0.6-point change should be reported")
	}
	if !meaningfulWindowsVolumeChange(0.506, 0.50) {
		t.Fatal("meaningful decrease should be reported")
	}
}

func TestWallpaperEngineIsNotLCDMediaFallback(t *testing.T) {
	if !isWallpaperEngineProcess("wallpaper64.exe") {
		t.Fatal("wallpaper64.exe should not be used as the current-media fallback")
	}
	if !isWallpaperEngineProcess("WALLPAPER32") {
		t.Fatal("wallpaper32 should be recognized without an extension")
	}
	if isWallpaperEngineProcess("brave.exe") {
		t.Fatal("real browser audio sessions should remain eligible")
	}
}
