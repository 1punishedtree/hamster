// Package i18n picks the Chinese or English wording of user-facing text.
// The front end reports the app language through Session.SetLanguage.
package i18n

import "sync/atomic"

var english atomic.Bool

// Set switches the language. Only "en" selects English; anything else is Chinese.
func Set(lang string) { english.Store(lang == "en") }

// Lang reports the current language: "zh" or "en".
func Lang() string {
	if english.Load() {
		return "en"
	}
	return "zh"
}

// T returns zh or en for the current language.
func T(zh, en string) string {
	if english.Load() {
		return en
	}
	return zh
}
