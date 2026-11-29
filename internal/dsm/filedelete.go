package dsm

import (
	"context"
	"time"

	"github.com/15b883/hamster/internal/i18n"
)

type deleteStart struct {
	TaskID string `json:"taskid"`
}

type deleteStatus struct {
	Finished bool `json:"finished"`
}

// DeleteFiles permanently deletes one or more paths. DSM runs this as a
// background task: start, poll status until finished, then stop the task so
// DSM can release it. A cancelled ctx stops polling and the task.
func (c *Client) DeleteFiles(ctx context.Context, sid string, paths []string) error {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.FileStation.Delete",
		Version: 2,
		Method:  "start",
		Params: map[string]string{
			"path":              mustJSONArray(paths),
			"accurate_progress": "true",
		},
	})
	if err != nil {
		return err
	}
	if err := env.Fail(i18n.T("删除失败", "Delete failed")); err != nil {
		return err
	}
	var started deleteStart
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
			API:     "SYNO.FileStation.Delete",
			Version: 2,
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
			API:     "SYNO.FileStation.Delete",
			Version: 2,
			Method:  "status",
			Params:  map[string]string{"taskid": started.TaskID},
		})
		if err != nil {
			return err
		}
		if err := env.Fail(i18n.T("删除失败", "Delete failed")); err != nil {
			return err
		}
		var status deleteStatus
		if err := DecodeData(env, &status); err != nil {
			return err
		}
		if status.Finished {
			return nil
		}
	}
}
