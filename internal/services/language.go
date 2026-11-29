package services

import "github.com/15b883/hamster/internal/i18n"

// SetLanguage tells Go which language to word messages in: "zh" or "en".
// The front end calls it at start-up and after every language switch.
func (s *Session) SetLanguage(lang string) { i18n.Set(lang) }
