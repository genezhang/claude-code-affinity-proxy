package main

import "testing"

func TestComposeAffinity(t *testing.T) {
	cases := []struct {
		name        string
		base        string
		agentID     string
		want        string
		wantChanged bool
	}{
		{"main agent untouched", "abc123", "", "", false},
		{"subagent namespaced under base", "abc123", "Explore@team", "abc123:Explore@team", true},
		{"subagent without base", "", "Explore@team", "Explore@team", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, changed := composeAffinity(tc.base, tc.agentID)
			if got != tc.want || changed != tc.wantChanged {
				t.Fatalf("composeAffinity(%q,%q) = (%q,%v); want (%q,%v)",
					tc.base, tc.agentID, got, changed, tc.want, tc.wantChanged)
			}
		})
	}
}
