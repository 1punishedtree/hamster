package dsm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSystemCompound(t *testing.T) {
	const body = `{"data":{"result":[
		{"data":{"model":"DS920+","firmware_ver":"7.2","up_time":"1:02:03","temperature":36,"cpu_vendor":"Intel","cpu_cores":"4","ram_size":4096}},
		{"data":{"server_name":null,"server_alias":"home"}}
	]}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("api") != "SYNO.Entry.Request" {
			t.Errorf("api %s", r.URL.Query().Get("api"))
		}
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	client := &Client{Endpoint: server.URL, HTTP: server.Client()}
	info, quick, err := client.SystemAndQuickConnect(context.Background(), "sid")
	if err != nil {
		t.Fatal(err)
	}
	if info == nil || info.Model != "DS920+" || info.Uptime == nil || *info.Uptime != 3723 {
		t.Fatalf("info = %+v", info)
	}
	if info.Temperature == nil || *info.Temperature != "36" {
		t.Fatalf("temp = %#v", info.Temperature)
	}
	if info.RAMSize == nil || *info.RAMSize != "4096" {
		t.Fatalf("ram = %#v", info.RAMSize)
	}
	if quick == nil || quick.ServerName != "home" {
		t.Fatalf("quick = %+v", quick)
	}
}

func TestNumericUptimeDropsSystemHalf(t *testing.T) {
	const body = `{"data":{"result":[
		{"data":{"model":"DS920+","up_time":3723}},
		{"data":{"server_name":"qc"}}
	]}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	client := &Client{Endpoint: server.URL, HTTP: server.Client()}
	info, quick, err := client.SystemAndQuickConnect(context.Background(), "sid")
	if err != nil {
		t.Fatal(err)
	}
	if info != nil {
		t.Fatalf("numeric up_time should drop system info, got %+v", info)
	}
	if quick == nil || quick.ServerName != "qc" {
		t.Fatalf("quick = %+v", quick)
	}
}

func TestEmptyServerNameDoesNotFallBack(t *testing.T) {
	var quick QuickConnect
	if err := json.Unmarshal([]byte(`{"server_name":"","server_alias":"alias"}`), &quick); err != nil {
		t.Fatal(err)
	}
	if quick.ServerName != "" {
		t.Fatalf("got %q", quick.ServerName)
	}
}

func TestDiskNumericSizeFailsStorage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"data":{"disks":[{"id":"sda","temp":41,"size_total":100}],"volumes":[]}}`))
	}))
	defer server.Close()
	client := &Client{Endpoint: server.URL, HTTP: server.Client()}
	_, err := client.LoadStorage(context.Background(), "sid")
	if err != ErrInvalidJSON {
		t.Fatalf("err = %v", err)
	}
}

func TestDiskTempNumber(t *testing.T) {
	var disk StorageDisk
	if err := json.Unmarshal([]byte(`{"id":"sda","temp":41,"size_total":"100"}`), &disk); err != nil {
		t.Fatal(err)
	}
	if disk.Temp != "41" || disk.SizeTotal != "100" {
		t.Fatalf("%+v", disk)
	}
}

func TestParseHMS(t *testing.T) {
	got, ok := ParseHMS("1:02:03")
	if !ok || got != 3723 {
		t.Fatalf("%d %v", got, ok)
	}
	if _, ok := ParseHMS("1:02"); ok {
		t.Fatal("expected reject")
	}
}
