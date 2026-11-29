package dsm

import (
	"testing"

	"github.com/15b883/hamster/internal/i18n"
)

func TestErrorTextFollowsLanguage(t *testing.T) {
	defer i18n.Set("zh")
	cases := []struct{ lang, fail, http, login string }{
		{"zh", "列出文件失败（code=-1）", "网络错误（HTTP 502）", "用户名或密码错误"},
		{"en", "Could not list files (code=-1)", "Network error (HTTP 502)", "Wrong user name or password"},
	}
	for _, c := range cases {
		i18n.Set(c.lang)
		if got := (Envelope{}).Fail(i18n.T("列出文件失败", "Could not list files")).Error(); got != c.fail {
			t.Errorf("%s Fail = %q, want %q", c.lang, got, c.fail)
		}
		if got := (&HTTPError{Status: 502}).Error(); got != c.http {
			t.Errorf("%s HTTPError = %q, want %q", c.lang, got, c.http)
		}
		if got := loginMessage(400); got != c.login {
			t.Errorf("%s loginMessage = %q, want %q", c.lang, got, c.login)
		}
	}
}
