package dsm

import (
	"context"
	"time"

	"github.com/15b883/hamster/internal/i18n"
)

type dirSizeStart struct {
	TaskID string `json:"taskid"`
}

type dirSizeStatus struct {
	Finished  bool  `json:"finished"`
	TotalSize int64 `json:"total_size"`
}

// DirSize returns the total byte size of one folder. DSM computes it as a
// background task: start, poll status until finished, then stop the task so
// DSM can release it. A cancelled ctx stops polling and the task.
func (c *Client) DirSize(ctx context.Context, sid, folderPath string) (int64, error) {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.FileStation.DirSize",
		Version: 2,
		Method:  "start",
		Params:  map[string]string{"path": mustJSONArray([]string{folderPath})},
	})
	if err != nil {
		return 0, err
	}
	if err := env.Fail(i18n.T("计算大小失败", "Could not calculate the size")); err != nil {
		return 0, err
	}
	var started dirSizeStart
	if err := DecodeData(env, &started); err != nil {
		return 0, err
	}
	if started.TaskID == "" {
		return 0, ErrInvalidJSON
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = c.Call(stopCtx, Request{
			SID:     sid,
			API:     "SYNO.FileStation.DirSize",
			Version: 2,
			Method:  "stop",
			Params:  map[string]string{"taskid": started.TaskID},
		})
	}()

	delay := 200 * time.Millisecond
	for {
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(delay):
		}
		if delay < time.Second {
			delay *= 2
		}
		env, err := c.Call(ctx, Request{
			SID:     sid,
			API:     "SYNO.FileStation.DirSize",
			Version: 2,
			Method:  "status",
			Params:  map[string]string{"taskid": started.TaskID},
		})
		if err != nil {
			return 0, err
		}
		if err := env.Fail(i18n.T("计算大小失败", "Could not calculate the size")); err != nil {
			return 0, err
		}
		var status dirSizeStatus
		if err := DecodeData(env, &status); err != nil {
			return 0, err
		}
		if status.Finished {
			return status.TotalSize, nil
		}
	}
}
