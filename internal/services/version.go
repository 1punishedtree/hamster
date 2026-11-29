package services

// Version is the app version shown on the About page. Release builds set it
// with -ldflags "-X github.com/15b883/hamster/internal/services.Version=1.2.3"
// (scripts/build-app.sh does this and writes the same value to Info.plist).
var Version = "dev"

// AppVersion returns the version baked into this build.
func (s *Session) AppVersion() string { return Version }
