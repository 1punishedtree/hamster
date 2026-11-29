package dsm

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/15b883/hamster/internal/i18n"
)

// ContainerDetail returns the raw data payload of SYNO.Docker.Container get.
// DSM answers with {"details": <docker inspect>, "profile": {...}}. The payload
// is left raw because its shape differs between Container Manager versions;
// the service layer reads it leniently.
func (c *Client) ContainerDetail(ctx context.Context, sid, name string) (json.RawMessage, error) {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.Docker.Container",
		Version: 1,
		Method:  "get",
		Params:  map[string]string{"name": name},
	})
	if err != nil {
		return nil, err
	}
	if err := env.Fail(i18n.T("读取容器详情失败", "Could not read container details")); err != nil {
		return nil, err
	}
	return env.Data, nil
}

// ContainerLogs returns the raw data payload of SYNO.Docker.Container.Log get,
// newest entries first.
func (c *Client) ContainerLogs(ctx context.Context, sid, name string, limit int) (json.RawMessage, error) {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.Docker.Container.Log",
		Version: 1,
		Method:  "get",
		Params: map[string]string{
			"name":     name,
			"limit":    strconv.Itoa(limit),
			"offset":   "0",
			"sort_dir": "DESC",
		},
	})
	if err != nil {
		return nil, err
	}
	if err := env.Fail(i18n.T("读取容器日志失败", "Could not read container logs")); err != nil {
		return nil, err
	}
	return env.Data, nil
}

// ContainerResources returns the raw data payload of
// SYNO.Docker.Container.Resource get: live CPU and memory for running containers.
func (c *Client) ContainerResources(ctx context.Context, sid string) (json.RawMessage, error) {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.Docker.Container.Resource",
		Version: 1,
		Method:  "get",
	})
	if err != nil {
		return nil, err
	}
	if err := env.Fail(i18n.T("读取容器资源失败", "Could not read container resources")); err != nil {
		return nil, err
	}
	return env.Data, nil
}
