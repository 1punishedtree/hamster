package i18n

import "testing"

func TestT(t *testing.T) {
	defer Set("zh")
	if Lang() != "zh" || T("中文", "English") != "中文" {
		t.Fatalf("default should be Chinese, got %q", Lang())
	}
	Set("en")
	if Lang() != "en" || T("中文", "English") != "English" {
		t.Fatalf("Set(en) did not switch, got %q", Lang())
	}
	Set("fr")
	if Lang() != "zh" {
		t.Fatalf("unknown language should fall back to Chinese, got %q", Lang())
	}
}
