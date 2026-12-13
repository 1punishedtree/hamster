package services

import (
	"context"
	"errors"
	"io"
	"net/url"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/15b883/hamster/internal/dsm"
	"github.com/15b883/hamster/internal/i18n"
)

func TestExplainUploadKeepsAUsefulCauseWithoutTheSessionURL(t *testing.T) {
	i18n.Set("zh")
	t.Cleanup(func() { i18n.Set("zh") })

	if got := explainUpload(&os.PathError{Op: "write", Path: "/tmp/Boundary-x.body", Err: syscall.ENOSPC}); got.Error() != "上传失败：磁盘空间不足" {
		t.Fatalf("disk full: %v", got)
	}
	if got := explainUpload(&dsm.HTTPError{Status: 413}); !strings.Contains(got.Error(), "413") {
		t.Fatalf("http: %v", got)
	}
	if !errors.Is(explainUpload(context.Canceled), context.Canceled) {
		t.Fatal("cancel was rewritten")
	}
	if got := explainUpload(dsm.ErrInvalidJSON); got.Error() != "上传失败：群晖返回的内容无法识别" {
		t.Fatalf("json: %v", got)
	}
	err := &url.Error{Op: "Post", URL: "https://nas.local/webapi/entry.cgi?_sid=secret-sid", Err: io.EOF}
	got := explainUpload(err).Error()
	if strings.Contains(got, "secret-sid") || strings.Contains(got, "entry.cgi") {
		t.Fatalf("leaked request url: %s", got)
	}
	if got != "上传失败：网络中断" {
		t.Fatalf("network: %s", got)
	}
	if got := explainUpload(errors.New("boom")); got.Error() != "上传失败" {
		t.Fatalf("unknown: %v", got)
	}
}
