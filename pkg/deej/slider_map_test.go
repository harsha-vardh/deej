package deej

import "testing"

func TestSliderMapFromEmptyConfigsDefaultsFirstSliderToMaster(t *testing.T) {
	mapping := sliderMapFromConfigs(nil, nil)
	targets, ok := mapping.get(0)
	if !ok || len(targets) != 1 || targets[0] != masterSessionName {
		t.Fatalf("expected slider 0 to map to %q by default, got %v (present=%t)", masterSessionName, targets, ok)
	}
	if _, ok := mapping.get(1); ok {
		t.Fatal("unexpected default mapping for slider 1")
	}
}

func TestSliderMapFromConfigsPreservesExplicitMappings(t *testing.T) {
	mapping := sliderMapFromConfigs(map[string][]string{"2": {"discord.exe"}}, nil)
	if _, ok := mapping.get(0); ok {
		t.Fatal("explicit mapping should disable the empty-config fallback")
	}
	targets, ok := mapping.get(2)
	if !ok || len(targets) != 1 || targets[0] != "discord.exe" {
		t.Fatalf("explicit mapping was not preserved: %v (present=%t)", targets, ok)
	}
}
