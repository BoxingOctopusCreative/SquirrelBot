package discord

import "testing"

func TestAutomodLogChannelIDs(t *testing.T) {
	cases := []struct {
		name    string
		on      bool
		logging string
		mod     string
		want    []string
	}{
		{name: "mod log only", mod: "mod", want: []string{"mod"}},
		{name: "nowhere", want: nil},
		{name: "logging and mod log", on: true, logging: "logs", mod: "mod", want: []string{"logs", "mod"}},
		{name: "same channel once", on: true, logging: "mod", mod: "mod", want: []string{"mod"}},
		{name: "logging falls back", on: true, mod: "mod", want: []string{"mod"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := automodLogChannelIDs(tc.on, tc.logging, tc.mod)
			if len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("got %v, want %v", got, tc.want)
				}
			}
		})
	}
}
