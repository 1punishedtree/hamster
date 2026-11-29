package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"

	"github.com/15b883/hamster/internal/i18n"
)

// PortRow is one published port.
type PortRow struct {
	Host      string `json:"host"`
	HostIP    string `json:"hostIp"`
	HostPort  string `json:"hostPort"`
	Container string `json:"container"`
	Protocol  string `json:"protocol"`
	// LAN is the address other devices on the local network can use, as
	// NAS-host:port. Empty when the port is bound to loopback only.
	LAN       string `json:"lan"`
	LocalOnly bool   `json:"localOnly"`
	// Family is "IPv4" or "IPv6" from the bind address; empty when unknown.
	Family string `json:"family"`
}

// MountRow is one bind mount or volume.
type MountRow struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Type        string `json:"type"`
}

// LabelRow is one container label.
type LabelRow struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// ContainerInfo is the Info tab payload.
type ContainerInfo struct {
	Name      string     `json:"name"`
	ID        string     `json:"id"`
	Image     string     `json:"image"`
	Status    string     `json:"status"`
	Running   bool       `json:"running"`
	Health    string     `json:"health"`
	StartedAt string     `json:"startedAt"`
	IP        string     `json:"ip"`
	Ports     []PortRow  `json:"ports"`
	Mounts    []MountRow `json:"mounts"`
	Labels    []LabelRow `json:"labels"`
}

// ContainerStats is the Stats tab payload. Found is false when DSM reports
// no live numbers, which is the normal case for a stopped container.
type ContainerStats struct {
	Found         bool    `json:"found"`
	CPU           float64 `json:"cpu"`
	Memory        int64   `json:"memory"`
	MemoryPercent float64 `json:"memoryPercent"`
}

// LogLine is one log entry, oldest first in the returned slice.
type LogLine struct {
	Time   string `json:"time"`
	Stream string `json:"stream"`
	Text   string `json:"text"`
}

const maxLogLines = 500

// Detail returns the Info tab data for one container.
func (d *Docker) Detail(ctx context.Context, name string) (ContainerInfo, error) {
	if strings.TrimSpace(name) == "" {
		return ContainerInfo{}, errors.New(i18n.T("容器名称无效", "Invalid container name"))
	}
	client, sid, err := d.core.API()
	if err != nil {
		return ContainerInfo{}, err
	}
	raw, err := client.ContainerDetail(ctx, sid, name)
	if err != nil {
		return ContainerInfo{}, explain(err, i18n.T("读取容器详情失败", "Could not read container details"))
	}
	info, err := parseContainerInfo(raw, name)
	if err != nil {
		return ContainerInfo{}, errors.New(i18n.T("读取容器详情失败", "Could not read container details"))
	}
	applyLAN(&info, d.core.State().Connection.Host)
	return info, nil
}

// applyLAN fills in the LAN address of each published port from the NAS host
// the user logged in with. Ports bound to loopback are marked local-only.
func applyLAN(info *ContainerInfo, nasHost string) {
	nasHost = strings.TrimSpace(nasHost)
	for i := range info.Ports {
		p := &info.Ports[i]
		if p.HostPort == "" {
			continue
		}
		p.Family = ipFamily(p.HostIP)
		switch p.HostIP {
		case "127.0.0.1", "::1", "localhost":
			p.LocalOnly = true
		case "", "0.0.0.0", "::":
			if nasHost != "" {
				p.LAN = net.JoinHostPort(nasHost, p.HostPort)
			}
		default:
			// Bound to one specific interface: that address is the one to use.
			p.LAN = net.JoinHostPort(p.HostIP, p.HostPort)
		}
	}
}

// ipFamily tells IPv4 from IPv6 by the bind address. An empty or unparsable
// address returns "" because the family cannot be known.
func ipFamily(ip string) string {
	parsed := net.ParseIP(strings.TrimSpace(ip))
	switch {
	case parsed == nil:
		return ""
	case parsed.To4() != nil:
		return "IPv4"
	default:
		return "IPv6"
	}
}

// Stats returns live CPU and memory for one container.
func (d *Docker) Stats(ctx context.Context, name string) (ContainerStats, error) {
	client, sid, err := d.core.API()
	if err != nil {
		return ContainerStats{}, err
	}
	raw, err := client.ContainerResources(ctx, sid)
	if err != nil {
		return ContainerStats{}, explain(err, i18n.T("读取容器资源失败", "Could not read container resources"))
	}
	return parseContainerStats(raw, name), nil
}

// Logs returns the most recent log lines, oldest first.
func (d *Docker) Logs(ctx context.Context, name string) ([]LogLine, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New(i18n.T("容器名称无效", "Invalid container name"))
	}
	client, sid, err := d.core.API()
	if err != nil {
		return nil, err
	}
	raw, err := client.ContainerLogs(ctx, sid, name, maxLogLines)
	if err != nil {
		return nil, explain(err, i18n.T("读取容器日志失败", "Could not read container logs"))
	}
	return parseContainerLogs(raw), nil
}

func parseContainerInfo(raw json.RawMessage, fallbackName string) (ContainerInfo, error) {
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return ContainerInfo{}, err
	}
	details := asMap(root["details"])
	profile := asMap(root["profile"])
	config := asMap(details["Config"])
	state := asMap(details["State"])
	network := asMap(details["NetworkSettings"])

	info := ContainerInfo{
		Name:      strings.TrimPrefix(firstString(details["Name"], profile["name"], fallbackName), "/"),
		Image:     firstString(config["Image"], profile["image"]),
		StartedAt: firstString(state["StartedAt"]),
		IP:        firstString(network["IPAddress"]),
		Ports:     []PortRow{},
		Mounts:    []MountRow{},
		Labels:    []LabelRow{},
	}
	id := firstString(details["Id"], profile["id"])
	if len(id) > 12 {
		id = id[:12]
	}
	info.ID = id

	info.Status = firstString(state["Status"])
	if running, ok := state["Running"].(bool); ok {
		info.Running = running
	} else {
		info.Running = info.Status == "running"
	}
	info.Health = firstString(asMap(state["Health"])["Status"])
	if info.IP == "" {
		// Containers on a user network keep the address under Networks.
		networks := asMap(network["Networks"])
		keys := sortedKeys(networks)
		for _, key := range keys {
			if ip := firstString(asMap(networks[key])["IPAddress"]); ip != "" {
				info.IP = ip
				break
			}
		}
	}

	ports := asMap(network["Ports"])
	for _, key := range sortedKeys(ports) {
		containerPort, protocol := key, "tcp"
		if i := strings.Index(key, "/"); i >= 0 {
			containerPort, protocol = key[:i], key[i+1:]
		}
		bindings, _ := ports[key].([]any)
		for _, binding := range bindings {
			b := asMap(binding)
			host := firstString(b["HostPort"])
			if host == "" {
				continue
			}
			if ip := firstString(b["HostIp"]); ip != "" {
				host = ip + ":" + host
			}
			info.Ports = append(info.Ports, PortRow{Host: host, HostIP: firstString(b["HostIp"]), HostPort: firstString(b["HostPort"]), Container: containerPort, Protocol: strings.ToUpper(protocol)})
		}
	}
	if len(info.Ports) == 0 {
		// Stopped containers have no live bindings; fall back to the saved profile.
		if list, ok := profile["port_bindings"].([]any); ok {
			for _, item := range list {
				p := asMap(item)
				host := firstString(p["host_port"])
				if host == "" {
					continue
				}
				protocol := strings.ToUpper(firstString(p["type"], "tcp"))
				info.Ports = append(info.Ports, PortRow{Host: host, HostPort: host, Container: firstString(p["container_port"]), Protocol: protocol})
			}
		}
	}

	if mounts, ok := details["Mounts"].([]any); ok {
		for _, item := range mounts {
			m := asMap(item)
			source := firstString(m["Name"], m["Source"])
			if source == "" {
				source = firstString(m["Source"])
			}
			info.Mounts = append(info.Mounts, MountRow{
				Source:      source,
				Destination: firstString(m["Destination"]),
				Type:        firstString(m["Type"]),
			})
		}
	}

	labels := asMap(config["Labels"])
	for _, key := range sortedKeys(labels) {
		info.Labels = append(info.Labels, LabelRow{Key: key, Value: firstString(labels[key])})
	}
	return info, nil
}

func parseContainerStats(raw json.RawMessage, name string) ContainerStats {
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return ContainerStats{}
	}
	list, _ := root["resources"].([]any)
	for _, item := range list {
		r := asMap(item)
		if firstString(r["name"]) != name {
			continue
		}
		return ContainerStats{
			Found:         true,
			CPU:           firstNumber(r["cpu"], r["cpu_percent"]),
			Memory:        int64(firstNumber(r["memory"], r["memory_usage"])),
			MemoryPercent: firstNumber(r["memoryPercent"], r["memory_percent"]),
		}
	}
	return ContainerStats{}
}

func parseContainerLogs(raw json.RawMessage) []LogLine {
	lines := []LogLine{}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return lines
	}
	list, _ := root["logs"].([]any)
	for _, item := range list {
		entry := asMap(item)
		text := firstString(entry["text"], entry["log"])
		if text == "" {
			continue
		}
		lines = append(lines, LogLine{
			Time:   firstString(entry["created"], entry["time"]),
			Stream: firstString(entry["stream"]),
			Text:   strings.TrimRight(text, "\r\n"),
		})
	}
	// DSM returns newest first; the UI reads top to bottom, oldest first.
	for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
		lines[i], lines[j] = lines[j], lines[i]
	}
	return lines
}

func asMap(value any) map[string]any {
	if m, ok := value.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// firstString returns the first non-empty value, rendered as text.
func firstString(values ...any) string {
	for _, value := range values {
		switch v := value.(type) {
		case string:
			if v != "" {
				return v
			}
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		case bool:
			return fmt.Sprintf("%t", v)
		}
	}
	return ""
}

func firstNumber(values ...any) float64 {
	for _, value := range values {
		switch v := value.(type) {
		case float64:
			return v
		case string:
			if n, err := strconv.ParseFloat(v, 64); err == nil {
				return n
			}
		}
	}
	return 0
}
