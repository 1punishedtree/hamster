package dsm

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestPostBodyKeepsSecretsOutOfURL(t *testing.T) {
	var gotURL string
	var gotBody string
	var gotType string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURL = r.URL.RawQuery
		gotType = r.Header.Get("Content-Type")
		buf, _ := io.ReadAll(r.Body)
		gotBody = string(buf)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"data":{"sid":"abc"}}`))
	}))
	defer server.Close()

	client := &Client{Endpoint: server.URL, HTTP: server.Client()}
	session, err := client.Login(context.Background(), "bob", "a+b&c=d ?中文")
	if err != nil {
		t.Fatal(err)
	}
	if session.SID != "abc" || session.Account != "bob" {
		t.Fatalf("session = %+v", session)
	}
	if gotURL != "" {
		t.Fatalf("password leaked into URL %q", gotURL)
	}
	if gotType != "application/x-www-form-urlencoded; charset=utf-8" {
		t.Fatalf("content type %q", gotType)
	}
	values, err := url.ParseQuery(gotBody)
	if err != nil {
		t.Fatal(err)
	}
	if values.Get("passwd") != "a+b&c=d ?中文" {
		t.Fatalf("passwd = %q body %q", values.Get("passwd"), gotBody)
	}
	if strings.Contains(gotBody, " ") || strings.Contains(gotBody, "+") {
		t.Fatalf("body should percent-encode space and plus: %q", gotBody)
	}
}

func TestLoginMessages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":false,"error":{"code":400}}`))
	}))
	defer server.Close()
	client := &Client{Endpoint: server.URL, HTTP: server.Client()}
	_, err := client.Login(context.Background(), "bob", "nope")
	op, ok := err.(*OpError)
	if !ok || op.Message != "用户名或密码错误" || op.Code != 400 {
		t.Fatalf("err = %#v", err)
	}
}

func TestHTTPStatusDiscardsBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"success":false}`))
	}))
	defer server.Close()
	client := &Client{Endpoint: server.URL, HTTP: server.Client()}
	_, err := client.Probe(context.Background(), "sid")
	httpErr, ok := err.(*HTTPError)
	if !ok || httpErr.Status != 502 {
		t.Fatalf("err = %#v", err)
	}
}

func TestFilenameStripsDirectories(t *testing.T) {
	if got := filenameFromHeader(`attachment; filename="../../report.zip"`); got != "report.zip" {
		t.Fatalf("got %q", got)
	}
	if got := filenameFromHeader(""); got != "download" {
		t.Fatalf("got %q", got)
	}
	header := `attachment; filename*=UTF-8''bad%22%0D%0Aname.txt`
	if got := filenameFromHeader(header); got != "bad\"\r\nname.txt" && got != "download" {
		// mime parser may not understand filename*. Either a decoded base name or download is acceptable
		// as long as it is not a path.
		if strings.Contains(got, "/") || strings.Contains(got, "..") {
			t.Fatalf("path leaked: %q", got)
		}
	}
}

func TestFilenameDecodesEncodedNames(t *testing.T) {
	cases := map[string]string{
		`attachment; filename="=?UTF-8?B?54Wn54mHLmpwZw==?="`: "照片.jpg",
		`attachment; filename="%E7%85%A7%E7%89%87.jpg"`:       "照片.jpg",
		`attachment; filename*=UTF-8''%E7%85%A7%E7%89%87.jpg`: "照片.jpg",
		`attachment; filename="photo.jpg"`:                    "photo.jpg",
		`attachment; filename="..%2F..%2Freport.zip"`:         "report.zip",
	}
	for header, want := range cases {
		if got := filenameFromHeader(header); got != want {
			t.Errorf("filenameFromHeader(%q) = %q, want %q", header, got, want)
		}
	}
}

func TestEscapeDisposition(t *testing.T) {
	if got := escapeDisp("bad\"\r\nname.txt"); got != "bad%22__name.txt" {
		t.Fatalf("got %q", got)
	}
}

func TestPermissionValueIgnoresDeny(t *testing.T) {
	yes := true
	no := false
	if PermissionValue(Permission{IsWritable: &yes, IsDeny: &yes}) != "rw" {
		t.Fatal("writable wins")
	}
	if PermissionValue(Permission{IsReadonly: &yes}) != "ro" {
		t.Fatal("readonly")
	}
	if PermissionValue(Permission{IsDeny: &no}) != "na" {
		t.Fatal("deny is not consulted")
	}
}
