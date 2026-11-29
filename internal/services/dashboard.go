package services

import (
	"context"
	"strconv"
	"strings"
	"sync"

	"github.com/15b883/hamster/internal/dsm"
	"github.com/15b883/hamster/internal/i18n"
)

// DashboardView is the 概览 screen. Zero-looking strings are "-" at the edge.
type StoragePoolView struct {
	Name  string `json:"name"`
	Total int64  `json:"total"`
}

type DashboardView struct {
	Model         string            `json:"model"`
	Uptime        int               `json:"uptime"`
	Firmware      string            `json:"firmware"`
	Hostname      string            `json:"hostname"`
	Temp          *float64          `json:"temp"`
	CPU           string            `json:"cpu"`
	RAM           string            `json:"ram"`
	StorageUsed   int64             `json:"storageUsed"`
	StorageTotal  int64             `json:"storageTotal"`
	StoragePools  []StoragePoolView `json:"storagePools"`
	DockerRunning int               `json:"dockerRunning"`
	DockerTotal   int               `json:"dockerTotal"`
	Errors        []string          `json:"errors"`
}

// Dashboard loads system, storage, and docker counts together.
type Dashboard struct{ core *Core }

func NewDashboard(core *Core) *Dashboard { return &Dashboard{core: core} }

func (d *Dashboard) ServiceName() string { return "Dashboard" }

// Load keeps whichever sections succeeded. Errors are already prefixed.
func (d *Dashboard) Load(ctx context.Context) (DashboardView, error) {
	client, sid, err := d.core.API()
	if err != nil {
		return DashboardView{Errors: []string{err.Error()}}, nil
	}
	view := DashboardView{Errors: []string{}}
	var mu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		info, quick, err := client.SystemAndQuickConnect(ctx, sid)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			view.Errors = append(view.Errors, "System: "+explain(err, "").Error())
			return
		}
		fillSystem(&view, info, quick)
	}()
	go func() {
		defer wg.Done()
		info, err := client.LoadStorage(ctx, sid)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			view.Errors = append(view.Errors, "Storage: "+explain(err, "").Error())
			return
		}
		fillStorage(&view, info)
	}()
	go func() {
		defer wg.Done()
		list, ok, _, err := client.ListContainers(ctx, sid)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			view.Errors = append(view.Errors, "Docker: "+explain(err, "").Error())
			return
		}
		if !ok {
			view.Errors = append(view.Errors, "Docker: request rejected")
			return
		}
		view.DockerTotal = len(list.Containers)
		for _, item := range list.Containers {
			if item.Running() {
				view.DockerRunning++
			}
		}
	}()
	wg.Wait()
	return view, nil
}

func fillStorage(view *DashboardView, info dsm.StorageInfo) {
	// Volume usage is actual occupied data. Pool "used" is allocated capacity,
	// which can equal the full pool size even when the volume is not full.
	var volumeUsed, volumeTotal int64
	for _, volume := range info.Volumes {
		if volume.Size == nil {
			continue
		}
		volumeTotal += parseInt(volume.Size.Total)
		volumeUsed += parseInt(volume.Size.Used)
	}

	var poolTotal int64
	for i, pool := range info.StoragePools {
		name := storagePoolName(pool, i)
		var total int64
		if pool.Size != nil {
			total = parseInt(pool.Size.Total)
		}
		view.StoragePools = append(view.StoragePools, StoragePoolView{Name: name, Total: total})
		poolTotal += total
	}

	view.StorageUsed = volumeUsed
	if poolTotal > 0 {
		view.StorageTotal = poolTotal
	} else {
		view.StorageTotal = volumeTotal
	}
}

func storagePoolName(pool dsm.StoragePool, index int) string {
	name := strings.TrimSpace(pool.Desc)
	if name != "" {
		return name
	}
	id := strings.TrimSpace(pool.ID)
	if id == "" {
		id = strconv.Itoa(index + 1)
	}
	return i18n.T("存储池 ", "Pool ") + id
}

func fillSystem(view *DashboardView, info *dsm.SystemInfo, quick *dsm.QuickConnect) {
	view.CPU = i18n.T("- · 0 核", "- · 0 cores")
	view.RAM = "-"
	if info != nil {
		view.Model = info.Model
		view.Firmware = info.FirmwareVer
		if info.Uptime != nil {
			view.Uptime = *info.Uptime
		}
		view.Temp = parseTemp(info)
		vendor := info.CPUVendor
		if vendor == "" {
			vendor = "-"
		}
		cores := "0"
		if info.CPUCores != nil && *info.CPUCores != "" {
			cores = *info.CPUCores
		}
		view.CPU = vendor + " · " + cores + i18n.T(" 核", " cores")
		view.RAM = ramLabel(info.RAMSize)
	}
	if quick != nil {
		view.Hostname = quick.ServerName
	}
}

func parseTemp(info *dsm.SystemInfo) *float64 {
	raw := ""
	if info.Temperature != nil && *info.Temperature != "" {
		raw = *info.Temperature
	} else if info.SysTemp != nil {
		raw = *info.SysTemp
	}
	if raw == "" {
		return nil
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || value <= 0 {
		return nil
	}
	return &value
}

func ramLabel(raw *string) string {
	if raw == nil || *raw == "" {
		return "-"
	}
	value, err := strconv.ParseFloat(*raw, 64)
	if err != nil {
		return "-"
	}
	return strconv.Itoa(int(value/1024)) + " GB"
}

func parseInt(raw string) int64 {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0
	}
	return value
}
