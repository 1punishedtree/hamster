package dsm

import (
	"context"
	"encoding/json"
)

// SystemInfo is SYNO.Core.System info inside a compound request.
// Uptime is seconds parsed from the up_time "H:MM:SS" string. A numeric
// up_time fails the whole object.
type SystemInfo struct {
	Model       string
	FirmwareVer string
	Uptime      *int
	Temperature *string
	SysTemp     *string
	CPUVendor   string
	CPUCores    *string
	RAMSize     *string
}

func (s *SystemInfo) UnmarshalJSON(buf []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(buf, &raw); err != nil {
		return err
	}
	var err error
	if s.Model, err = strictString(raw, "model"); err != nil {
		return err
	}
	if s.FirmwareVer, err = strictString(raw, "firmware_ver"); err != nil {
		return err
	}
	if s.CPUVendor, err = strictString(raw, "cpu_vendor"); err != nil {
		return err
	}
	if value, ok := raw["up_time"]; ok && string(value) != "null" {
		var text string
		if err := json.Unmarshal(value, &text); err != nil {
			return err
		}
		if seconds, ok := ParseHMS(text); ok {
			s.Uptime = &seconds
		}
	}
	s.Temperature = lenientPtr(raw["temperature"])
	s.SysTemp = lenientPtr(raw["sys_temp"])
	s.CPUCores = lenientPtr(raw["cpu_cores"])
	s.RAMSize = lenientPtr(raw["ram_size"])
	return nil
}

func lenientPtr(raw json.RawMessage) *string {
	text, ok := LenientString(raw)
	if !ok {
		return nil
	}
	return &text
}

// QuickConnect keeps server_name when that key is a string, including empty.
// A missing or null server_name falls back to server_alias. A non-string
// server_name fails the object.
type QuickConnect struct {
	ServerName string
}

func (q *QuickConnect) UnmarshalJSON(buf []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(buf, &raw); err != nil {
		return err
	}
	if value, ok := raw["server_name"]; ok && string(value) != "null" {
		var text string
		if err := json.Unmarshal(value, &text); err != nil {
			return err
		}
		q.ServerName = text
		return nil
	}
	if value, ok := raw["server_alias"]; ok && string(value) != "null" {
		var text string
		if err := json.Unmarshal(value, &text); err != nil {
			return err
		}
		q.ServerName = text
	}
	return nil
}

// SystemAndQuickConnect runs the two info calls as one compound request.
// A failed or undecodable half becomes nil. The outer success flag is ignored.
// An outer JSON failure or a non-2xx response is returned.
func (c *Client) SystemAndQuickConnect(ctx context.Context, sid string) (*SystemInfo, *QuickConnect, error) {
	compound := `[{"api":"SYNO.Core.System","method":"info","version":3},{"api":"SYNO.Core.QuickConnect","method":"get","version":2}]`
	body, err := c.Do(ctx, Request{
		SID:     sid,
		API:     "SYNO.Entry.Request",
		Version: 1,
		Method:  "request",
		Params: map[string]string{
			"stop_when_error": "false",
			"mode":            "sequential",
			"compound":        compound,
		},
	})
	if err != nil {
		return nil, nil, err
	}
	var outer struct {
		Data struct {
			Result []struct {
				Data json.RawMessage `json:"data"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &outer); err != nil {
		return nil, nil, err
	}
	var info *SystemInfo
	var quick *QuickConnect
	if len(outer.Data.Result) > 0 {
		info = decodeHalf[SystemInfo](outer.Data.Result[0].Data)
	}
	if len(outer.Data.Result) > 1 {
		quick = decodeHalf[QuickConnect](outer.Data.Result[1].Data)
	}
	return info, quick, nil
}

func decodeHalf[T any](raw json.RawMessage) *T {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil
	}
	return &value
}
