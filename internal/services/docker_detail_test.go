package services

import (
	"encoding/json"
	"testing"
)

const inspectSample = `{
  "details": {
    "Id": "72572e079ea3aaaaaaaaaaaaaaaa",
    "Name": "/dash-pg",
    "Config": {"Image": "postgres:18", "Labels": {"b.key": "2", "a.key": "1"}},
    "State": {"Status": "running", "Running": true, "StartedAt": "2026-11-24T05:00:00Z", "Health": {"Status": "healthy"}},
    "NetworkSettings": {
      "IPAddress": "",
      "Networks": {"bridge": {"IPAddress": "192.168.107.2"}},
      "Ports": {"5432/tcp": [{"HostIp": "127.0.0.1", "HostPort": "5432"}], "80/tcp": null}
    },
    "Mounts": [{"Type": "volume", "Name": "pgdata", "Source": "/var/lib/docker/volumes/pgdata", "Destination": "/var/lib/postgresql"}]
  },
  "profile": {}
}`

func TestParseContainerInfoRunning(t *testing.T) {
	info, err := parseContainerInfo(json.RawMessage(inspectSample), "dash-pg")
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "dash-pg" || info.ID != "72572e079ea3" || info.Image != "postgres:18" {
		t.Fatalf("basic = %+v", info)
	}
	if !info.Running || info.Health != "healthy" || info.IP != "192.168.107.2" {
		t.Fatalf("state = %+v", info)
	}
	if len(info.Ports) != 1 || info.Ports[0].Host != "127.0.0.1:5432" || info.Ports[0].Container != "5432" || info.Ports[0].Protocol != "TCP" {
		t.Fatalf("ports = %+v", info.Ports)
	}
	if len(info.Mounts) != 1 || info.Mounts[0].Source != "pgdata" || info.Mounts[0].Destination != "/var/lib/postgresql" {
		t.Fatalf("mounts = %+v", info.Mounts)
	}
	if len(info.Labels) != 2 || info.Labels[0].Key != "a.key" {
		t.Fatalf("labels = %+v", info.Labels)
	}
}

func TestParseContainerInfoStoppedUsesProfilePorts(t *testing.T) {
	raw := `{"details":{"Name":"/x","State":{"Status":"exited"}},"profile":{"port_bindings":[{"host_port":8080,"container_port":80,"type":"tcp"}]}}`
	info, err := parseContainerInfo(json.RawMessage(raw), "x")
	if err != nil {
		t.Fatal(err)
	}
	if info.Running {
		t.Fatal("exited container must not be running")
	}
	if len(info.Ports) != 1 || info.Ports[0].Host != "8080" || info.Ports[0].Container != "80" {
		t.Fatalf("ports = %+v", info.Ports)
	}
}

func TestParseContainerInfoMissingFields(t *testing.T) {
	info, err := parseContainerInfo(json.RawMessage(`{}`), "fallback")
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "fallback" || len(info.Ports) != 0 || len(info.Mounts) != 0 || len(info.Labels) != 0 {
		t.Fatalf("info = %+v", info)
	}
	if _, err := parseContainerInfo(json.RawMessage(`not json`), "x"); err == nil {
		t.Fatal("expected error for invalid json")
	}
}

func TestParseContainerLogsOldestFirst(t *testing.T) {
	raw := `{"logs":[{"created":"t2","stream":"stdout","text":"second\n"},{"created":"t1","stream":"stderr","text":"first"},{"text":""}]}`
	lines := parseContainerLogs(json.RawMessage(raw))
	if len(lines) != 2 || lines[0].Text != "first" || lines[1].Text != "second" {
		t.Fatalf("lines = %+v", lines)
	}
}

func TestParseContainerStats(t *testing.T) {
	raw := `{"resources":[{"name":"a","cpu":1.5,"memory":1048576,"memory_percent":2.5}]}`
	got := parseContainerStats(json.RawMessage(raw), "a")
	if !got.Found || got.CPU != 1.5 || got.Memory != 1048576 || got.MemoryPercent != 2.5 {
		t.Fatalf("stats = %+v", got)
	}
	if parseContainerStats(json.RawMessage(raw), "missing").Found {
		t.Fatal("unknown container must not be found")
	}
}
