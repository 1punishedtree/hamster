package services

import (
	"testing"

	"github.com/15b883/hamster/internal/dsm"
	"github.com/15b883/hamster/internal/i18n"
)

func TestSetLanguageSwitchesGoText(t *testing.T) {
	defer i18n.Set("zh")
	cores := "2"
	info := &dsm.SystemInfo{CPUVendor: "AMD", CPUCores: &cores}
	cases := []struct{ lang, cpu, pool string }{
		{"zh", "AMD · 2 核", "存储池 1"},
		{"en", "AMD · 2 cores", "Pool 1"},
	}
	for _, c := range cases {
		(&Session{}).SetLanguage(c.lang)
		if i18n.Lang() != c.lang {
			t.Fatalf("Lang() = %q, want %q", i18n.Lang(), c.lang)
		}
		var view DashboardView
		fillSystem(&view, info, nil)
		if view.CPU != c.cpu {
			t.Errorf("%s CPU = %q, want %q", c.lang, view.CPU, c.cpu)
		}
		if got := storagePoolName(dsm.StoragePool{ID: "1"}, 0); got != c.pool {
			t.Errorf("%s pool = %q, want %q", c.lang, got, c.pool)
		}
	}
}
