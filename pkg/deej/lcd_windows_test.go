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
