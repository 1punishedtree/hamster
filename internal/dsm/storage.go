package dsm

import (
	"context"
	"encoding/json"

	"github.com/15b883/hamster/internal/i18n"
)

// StorageInfo is the load_info payload. Size strings are strict: a number fails the parent.
type StorageInfo struct {
	StoragePools []StoragePool   `json:"storagePools"`
	Disks        []StorageDisk   `json:"disks"`
	Volumes      []StorageVolume `json:"volumes"`
}

type StoragePool struct {
	ID            string       `json:"id"`
	Desc          string       `json:"desc"`
	Status        string       `json:"status"`
	SummaryStatus string       `json:"summary_status"`
	DeviceType    string       `json:"device_type"`
	RaidType      string       `json:"raidType"`
	Disks         []string     `json:"disks"`
	Size          *StorageSize `json:"size"`
}

type StorageVolume struct {
	ID       string       `json:"id"`
	VolPath  string       `json:"vol_path"`
	FSType   string       `json:"fs_type"`
	PoolPath string       `json:"pool_path"`
	Size     *StorageSize `json:"size"`
}

type StorageSize struct {
	Total string `json:"total"`
	Used  string `json:"used"`
}

// StorageDisk decodes temp as a string or a number. Every other field is a strict string.
type StorageDisk struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	SmartStatus string `json:"smart_status"`
	Temp        string `json:"temp"`
	Vendor      string `json:"vendor"`
	Model       string `json:"model"`
	SizeTotal   string `json:"size_total"`
	UsedBy      string `json:"used_by"`
}

func (d *StorageDisk) UnmarshalJSON(buf []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(buf, &raw); err != nil {
		return err
	}
	var err error
	if d.ID, err = strictString(raw, "id"); err != nil {
		return err
	}
	if d.Name, err = strictString(raw, "name"); err != nil {
		return err
	}
	if d.Status, err = strictString(raw, "status"); err != nil {
		return err
	}
	if d.SmartStatus, err = strictString(raw, "smart_status"); err != nil {
		return err
	}
	if d.Vendor, err = strictString(raw, "vendor"); err != nil {
		return err
	}
	if d.Model, err = strictString(raw, "model"); err != nil {
		return err
	}
	if d.SizeTotal, err = strictString(raw, "size_total"); err != nil {
		return err
	}
	if d.UsedBy, err = strictString(raw, "used_by"); err != nil {
		return err
	}
	if text, ok := LenientString(raw["temp"]); ok {
		d.Temp = text
	}
	return nil
}

// LoadStorage calls SYNO.Storage.CGI.Storage load_info.
// Success with no data returns an empty value rather than an error.
func (c *Client) LoadStorage(ctx context.Context, sid string) (StorageInfo, error) {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.Storage.CGI.Storage",
		Version: 1,
		Method:  "load_info",
	})
	if err != nil {
		return StorageInfo{}, err
	}
	if err := env.Fail(i18n.T("读取存储信息失败", "Could not read storage info")); err != nil {
		return StorageInfo{}, err
	}
	var info StorageInfo
	if err := DecodeData(env, &info); err != nil {
		if DataMissing(err) {
			return StorageInfo{}, nil
		}
		return StorageInfo{}, err
	}
	return info, nil
}
