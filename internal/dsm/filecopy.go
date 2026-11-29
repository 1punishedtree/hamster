package dsm

import (
	"context"
	"time"

	"github.com/15b883/hamster/internal/i18n"
)

type copyMoveStart struct {
	TaskID string `json:"taskid"`
}

type copyMoveStatus struct {
	Finished bool `json:"finished"`
}

// MoveFiles moves one or more paths into destFolder. DSM runs this as a
// background task: start, poll status until finished, then stop the task so
// DSM can release it. A cancelled ctx stops polling and the task.
func (c *Client) MoveFiles(ctx context.Context, sid string, paths []string, destFolder string) error {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.FileStation.CopyMove",
		Version: 3,
		Method:  "start",
		Params: map[string]string{
			"path":              mustJSONArray(paths),
			"dest_folder_path":  destFolder,
			"remove_src":        "true",
			"accurate_progress": "true",
		},
	})
	if err != nil {
		return err
	}
	if err := env.Fail(i18n.T("移动失败", "Move failed")); err != nil {
		return err
	}
	var started copyMoveStart
	if err := DecodeData(env, &started); err != nil {
		return err
	}
	if started.TaskID == "" {
		return ErrInvalidJSON
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = c.Call(stopCtx, Request{
			SID:     sid,
			API:     "SYNO.FileStation.CopyMove",
			Version: 3,
			Method:  "stop",
			Params:  map[string]string{"taskid": started.TaskID},
		})
	}()

	delay := 200 * time.Millisecond
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		if delay < time.Second {
			delay *= 2
		}
		env, err := c.Call(ctx, Request{
			SID:     sid,
			API:     "SYNO.FileStation.CopyMove",
			Version: 3,
			Method:  "status",
			Params:  map[string]string{"taskid": started.TaskID},
		})
		if err != nil {
			return err
		}
		if err := env.Fail(i18n.T("移动失败", "Move failed")); err != nil {
			return err
		}
		var status copyMoveStatus
		if err := DecodeData(env, &status); err != nil {
			return err
		}
		if status.Finished {
			return nil
		}
	}
}
