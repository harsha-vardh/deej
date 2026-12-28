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
