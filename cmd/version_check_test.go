package cmd

import "testing"

func TestVersionsCompatible(t *testing.T) {
	for _, tc := range []struct {
		current, required string
		want bool
	}{
		{"v1.2.0", "1.2.0", true},
		{"v1.2.0-beta.1", "v1.2.0-beta.1", true},
		{"1.2.0-beta.1", "1.2.0", false},
		{"1.2.0", "1.2.0-beta.1", false},
		{"1.2.0-beta.2", "1.2.0-beta.1", false},
		{"1.2.0-rc.1", "1.2.0", false},
		{"1.2.0-beta.1-dirty", "1.2.0-beta.1", true},
		{"1.2.0-1-gff58aa8", "1.2.0", true},
		{"1.2.0-1-gff58aa8-dirty", "1.2.0", true},
		{"1.2.0-beta.1-2-gff58aa8", "1.2.0-beta.1", true},
		{"1.2.0-beta.1-2-gff58aa8", "1.2.0", false},
		{"1.2.0-unknown", "1.2.0", false},
		{"1.2.1", "1.2.0", false},
		{"dev", "1.2.0", false},
	} {
		t.Run(tc.current+"/"+tc.required, func(t *testing.T) {
			if got := versionsCompatible(normalizeVersion(tc.current), normalizeVersion(tc.required)); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
