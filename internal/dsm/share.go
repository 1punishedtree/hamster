package dsm

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/15b883/hamster/internal/i18n"
)

// Share is a shared folder from SYNO.Core.Share.
type Share struct {
	Name    string `json:"name"`
	VolPath string `json:"vol_path"`
	Desc    string `json:"desc"`
}

// Permission is one ACL row. Bool pointers stay nil when the key is absent.
type Permission struct {
	Name       string `json:"name"`
	IsWritable *bool  `json:"is_writable"`
	IsReadonly *bool  `json:"is_readonly"`
	IsDeny     *bool  `json:"is_deny"`
}

func (c *Client) ListCoreShares(ctx context.Context, sid string) ([]Share, error) {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.Core.Share",
		Version: 1,
		Method:  "list",
		Params:  map[string]string{"additional": `["vol_path"]`},
	})
	if err != nil {
		return nil, err
	}
	if err := env.Fail(i18n.T("读取共享文件夹失败", "Could not read shared folders")); err != nil {
		return nil, err
	}
	return RequiredList[Share](env, "shares")
}

// ListSharePermissions does not page. offset and limit are sent as decimal strings.
func (c *Client) ListSharePermissions(ctx context.Context, sid, shareName, userGroupType string, offset, limit int) ([]Permission, error) {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.Core.Share.Permission",
		Version: 1,
		Method:  "list",
		Params: map[string]string{
			"name":            shareName,
			"user_group_type": userGroupType,
			"offset":          strconv.Itoa(offset),
			"limit":           strconv.Itoa(limit),
		},
	})
	if err != nil {
		return nil, err
	}
	if err := env.Fail(i18n.T("读取共享权限失败", "Could not read share permissions")); err != nil {
		return nil, err
	}
	return RequiredList[Permission](env, "items")
}

// SetSharePermission sends the ACL as a JSON array on the query string (GET).
// permission is "rw", "ro", or "na".
func (c *Client) SetSharePermission(ctx context.Context, sid, shareName, account, userGroupType, permission string) error {
	row := map[string]any{
		"name":        account,
		"is_custom":   false,
		"is_readonly": permission == "ro",
		"is_writable": permission == "rw",
		"is_deny":     permission == "na",
	}
	raw, err := json.Marshal([]any{row})
	if err != nil {
		return err
	}
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.Core.Share.Permission",
		Version: 1,
		Method:  "set",
		Params: map[string]string{
			"name":            shareName,
			"user_group_type": userGroupType,
			"permissions":     string(raw),
		},
	})
	if err != nil {
		return err
	}
	return env.Fail(i18n.T("设置共享权限失败", "Could not set share permissions"))
}

// PermissionValue maps DSM flags onto RW / RO / NA. is_deny is not consulted.
func PermissionValue(item Permission) string {
	if item.IsWritable != nil && *item.IsWritable {
		return "rw"
	}
	if item.IsReadonly != nil && *item.IsReadonly {
		return "ro"
	}
	return "na"
}
