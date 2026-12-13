package dsm

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/15b883/hamster/internal/i18n"
)

// File is one File Station share or directory entry.
type File struct {
	Name       string    `json:"name"`
	IsDir      bool      `json:"isdir"`
	Path       string    `json:"path"`
	Additional *FileInfo `json:"additional"`
}

// FileInfo holds the additional fields requested from list and list_share.
type FileInfo struct {
	Size *int64 `json:"size"`
	Time *struct {
		MTime *int64 `json:"mtime"`
	} `json:"time"`
	Owner *struct {
		User string `json:"user"`
	} `json:"owner"`
	RealPath string `json:"real_path"`
}

const fileAdditional = `["size","time","owner","real_path"]`

func (c *Client) ListFileShares(ctx context.Context, sid string, offset, limit int) ([]File, error) {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.FileStation.List",
		Version: 2,
		Method:  "list_share",
		Params: map[string]string{
			"offset":         strconv.Itoa(offset),
			"limit":          strconv.Itoa(limit),
			"sort_by":        "name",
			"sort_direction": "asc",
			"additional":     fileAdditional,
		},
	})
	if err != nil {
		return nil, err
	}
	if err := env.Fail(i18n.T("列出共享文件夹失败", "Could not list shared folders")); err != nil {
		return nil, err
	}
	return RequiredList[File](env, "shares")
}

func (c *Client) ListFolder(ctx context.Context, sid, folderPath string, offset, limit int) ([]File, error) {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.FileStation.List",
		Version: 2,
		Method:  "list",
		Params: map[string]string{
			"folder_path":    folderPath,
			"offset":         strconv.Itoa(offset),
			"limit":          strconv.Itoa(limit),
			"sort_by":        "name",
			"sort_direction": "asc",
			"additional":     fileAdditional,
		},
	})
	if err != nil {
		return nil, err
	}
	if err := env.Fail(i18n.T("列出文件失败", "Could not list files")); err != nil {
		return nil, err
	}
	return RequiredList[File](env, "files")
}

func (c *Client) RenameFile(ctx context.Context, sid, path, name string) error {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.FileStation.Rename",
		Version: 2,
		Method:  "rename",
		Params: map[string]string{
			"path":       mustJSONArray([]string{path}),
			"name":       mustJSONArray([]string{name}),
			"additional": `["size","time","owner"]`,
		},
	})
	if err != nil {
		return err
	}
	return env.Fail(i18n.T("重命名失败", "Rename failed"))
}

// ThumbnailURL builds a File Station thumbnail URL for one file.
func (c *Client) ThumbnailURL(sid, filePath, size string) (string, error) {
	endpoint, err := c.entry()
	if err != nil {
		return "", ErrInvalidURL
	}
	if size != "small" && size != "medium" && size != "large" {
		return "", ErrInvalidURL
	}
	items := [][2]string{
		{"api", "SYNO.FileStation.Thumb"},
		{"version", "2"},
		{"method", "get"},
		{"path", filePath},
		{"size", size},
		{"rotate", "true"},
		{"_sid", sid},
	}
	return endpoint + "?" + EncodeForm(items), nil
}

// DownloadURL builds the File Station download URL. mode is always "download".
func (c *Client) DownloadURL(sid string, paths []string) (string, error) {
	endpoint, err := c.entry()
	if err != nil {
		return "", ErrInvalidURL
	}
	req := Request{
		API:     "SYNO.FileStation.Download",
		Version: 2,
		Method:  "download",
		Params: map[string]string{
			"path": mustJSONArray(paths),
			"mode": "download",
		},
	}
	// The Swift client puts _sid after path and mode, not in the shared helper order.
	items := [][2]string{
		{"api", req.API},
		{"version", "2"},
		{"method", "download"},
		{"path", req.Params["path"]},
		{"mode", "download"},
		{"_sid", sid},
	}
	return endpoint + "?" + EncodeForm(items), nil
}

// UploadURL is the multipart target. The sid is on the query string.
func (c *Client) UploadURL(sid string) (string, error) {
	endpoint, err := c.entry()
	if err != nil {
		return "", ErrInvalidURL
	}
	items := [][2]string{
		{"api", "SYNO.FileStation.Upload"},
		{"version", "2"},
		{"method", "upload"},
		{"_sid", sid},
	}
	return endpoint + "?" + EncodeForm(items), nil
}

// UploadFile posts one file. The decoded envelope is returned even when Success is false.
func (c *Client) UploadFile(ctx context.Context, sid, filePath, destFolder string, overwrite, createParents bool, progress func(float64), pacer Pacer) (Envelope, error) {
	target, err := c.UploadURL(sid)
	if err != nil {
		return Envelope{}, err
	}
	body, err := c.Upload(ctx, target, filePath, map[string]string{
		"path":           destFolder,
		"overwrite":      strconv.FormatBool(overwrite),
		"create_parents": strconv.FormatBool(createParents),
	}, progress, pacer)
	if err != nil {
		return Envelope{}, err
	}
	var env Envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return Envelope{}, ErrInvalidJSON
	}
	return env, nil
}

// CreateFolder makes one folder named name inside parent.
// forceParent creates missing parent folders instead of failing when they are absent.
// An existing folder is not success: DSM returns code 414 and Fail reports it.
func (c *Client) CreateFolder(ctx context.Context, sid, parent, name string, forceParent bool) error {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.FileStation.CreateFolder",
		Version: 2,
		Method:  "create",
		Params: map[string]string{
			"folder_path":  mustJSONArray([]string{parent}),
			"name":         mustJSONArray([]string{name}),
			"force_parent": strconv.FormatBool(forceParent),
		},
	})
	if err != nil {
		return err
	}
	return env.Fail(i18n.T("新建文件夹失败", "Could not create the folder"))
}
