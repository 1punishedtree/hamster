package services

import "testing"

func TestApplyLAN(t *testing.T) {
	info := ContainerInfo{Ports: []PortRow{
		{Host: "0.0.0.0:8080", HostIP: "0.0.0.0", HostPort: "8080"},
		{Host: "9000", HostIP: "", HostPort: "9000"},
		{Host: "127.0.0.1:5432", HostIP: "127.0.0.1", HostPort: "5432"},
		{Host: "192.168.1.9:3000", HostIP: "192.168.1.9", HostPort: "3000"},
		{Host: "", HostIP: "", HostPort: ""},
	}}
	applyLAN(&info, " 192.168.1.2 ")

	if got := info.Ports[0].LAN; got != "192.168.1.2:8080" || info.Ports[0].LocalOnly {
		t.Fatalf("0.0.0.0 binding: LAN=%q localOnly=%v", got, info.Ports[0].LocalOnly)
	}
	if got := info.Ports[1].LAN; got != "192.168.1.2:9000" {
		t.Fatalf("empty HostIp binding: LAN=%q", got)
	}
	if info.Ports[2].LAN != "" || !info.Ports[2].LocalOnly {
		t.Fatalf("loopback binding: LAN=%q localOnly=%v", info.Ports[2].LAN, info.Ports[2].LocalOnly)
	}
	if got := info.Ports[3].LAN; got != "192.168.1.9:3000" {
		t.Fatalf("specific interface binding: LAN=%q", got)
	}
	if info.Ports[4].LAN != "" || info.Ports[4].LocalOnly {
		t.Fatalf("no host port should stay empty: %+v", info.Ports[4])
	}
}

func TestApplyLANWithoutHost(t *testing.T) {
	info := ContainerInfo{Ports: []PortRow{{Host: "8080", HostPort: "8080"}}}
	applyLAN(&info, "")
	if info.Ports[0].LAN != "" {
		t.Fatalf("LAN should be empty without a NAS host, got %q", info.Ports[0].LAN)
	}
}
