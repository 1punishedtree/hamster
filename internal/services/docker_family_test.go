package services

import "testing"

func TestIPFamily(t *testing.T) {
	cases := map[string]string{
		"0.0.0.0":     "IPv4",
		"127.0.0.1":   "IPv4",
		"192.168.1.9": "IPv4",
		"::":          "IPv6",
		"::1":         "IPv6",
		"fe80::1":     "IPv6",
		"":            "",
		"localhost":   "",
	}
	for in, want := range cases {
		if got := ipFamily(in); got != want {
			t.Errorf("ipFamily(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestApplyLANSetsFamily(t *testing.T) {
	info := ContainerInfo{Ports: []PortRow{
		{HostIP: "0.0.0.0", HostPort: "5433"},
		{HostIP: "::", HostPort: "5433"},
	}}
	applyLAN(&info, "192.168.1.100")
	if info.Ports[0].Family != "IPv4" || info.Ports[1].Family != "IPv6" {
		t.Fatalf("families = %q, %q", info.Ports[0].Family, info.Ports[1].Family)
	}
}
