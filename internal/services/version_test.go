package services

import "testing"

func TestAppVersionReportsBuildVersion(t *testing.T) {
	previous := Version
	t.Cleanup(func() { Version = previous })

	Version = "9.8.7"
	if got := NewSession(NewCore(nil, nil)).AppVersion(); got != "9.8.7" {
		t.Fatalf("AppVersion() = %q, want 9.8.7", got)
	}
}
