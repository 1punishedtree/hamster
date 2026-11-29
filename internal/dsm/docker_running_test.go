package dsm

import "testing"

func TestContainerRunning(t *testing.T) {
	cases := map[string]bool{
		"running":           true,
		"Running":           true,
		" running ":         true,
		"Up 3 hours":        true,
		"up":                true,
		"stopped":           false,
		"exited":            false,
		"Exited (0) 2h ago": false,
		"paused":            false,
		"":                  false,
	}
	for status, want := range cases {
		if got := (Container{Status: status}).Running(); got != want {
			t.Errorf("Running(%q) = %v, want %v", status, got, want)
		}
	}
}
