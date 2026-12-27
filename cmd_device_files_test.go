package main

import (
	"testing"
)

func TestParseForwardPort(t *testing.T) {
	valid := []struct {
		raw  string
		want uint16
	}{
		{"1", 1},
		{"8100", 8100},
		{"65535", 65535},
	}
	for _, tc := range valid {
		got, err := parseForwardPort(tc.raw)
		if err != nil {
			t.Fatalf("parseForwardPort(%q) unexpected error: %v", tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("parseForwardPort(%q) = %d, want %d", tc.raw, got, tc.want)
		}
	}

	invalid := []string{"", "0", "-1", "65536", "70000", "abc"}
	for _, raw := range invalid {
		if got, err := parseForwardPort(raw); err == nil {
			t.Fatalf("parseForwardPort(%q) = %d, expected error", raw, got)
		}
	}
}
