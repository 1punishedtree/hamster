package dsm

import (
	"context"
	"strings"

	"github.com/15b883/hamster/internal/i18n"
)

// Container is one row from SYNO.Docker.Container list.
// Identity is container_id, then id, then name. There is no random fallback.
type Container struct {
	ContainerID string `json:"container_id"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	Status      string `json:"status"`
}

// Running reports whether the container is up. Container Manager on DSM 7.2
// reports "running"; the older Docker package used docker ps text ("Up 3 hours").
// The Docker page uses the same rule in docker.js isRunning.
func (c Container) Running() bool {
	status := strings.ToLower(strings.TrimSpace(c.Status))
	return strings.HasPrefix(status, "running") || strings.HasPrefix(status, "up")
}

// Ref is the id passed to start, stop, and delete.
func (c Container) Ref() string {
	if c.ContainerID != "" {
		return c.ContainerID
	}
	if c.ID != "" {
		return c.ID
	}
	return c.Name
}

// Image is one row from SYNO.Docker.Image list.
type Image struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (img Image) Ref() string {
	if img.ID != "" {
		return img.ID
	}
	return img.Name
}

type ContainerList struct {
	Containers []Container `json:"containers"`
}

type ImageList struct {
	Images []Image `json:"images"`
}

// ListContainers returns the envelope success flag. A rejected request is not an error.
func (c *Client) ListContainers(ctx context.Context, sid string) (ContainerList, bool, int, error) {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.Docker.Container",
		Version: 1,
		Method:  "list",
		Params:  map[string]string{"limit": "1000", "offset": "0"},
	})
	if err != nil {
		return ContainerList{}, false, 0, err
	}
	var data ContainerList
	if env.Success {
		if err := DecodeData(env, &data); err != nil && !DataMissing(err) {
			return ContainerList{}, false, env.Code(), err
		}
	}
	if data.Containers == nil {
		data.Containers = []Container{}
	}
	return data, env.Success, env.Code(), nil
}

func (c *Client) ListImages(ctx context.Context, sid string) (ImageList, bool, int, error) {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.Docker.Image",
		Version: 1,
		Method:  "list",
		Params:  map[string]string{"limit": "1000", "offset": "0"},
	})
	if err != nil {
		return ImageList{}, false, 0, err
	}
	var data ImageList
	if env.Success {
		if err := DecodeData(env, &data); err != nil && !DataMissing(err) {
			return ImageList{}, false, env.Code(), err
		}
	}
	if data.Images == nil {
		data.Images = []Image{}
	}
	return data, env.Success, env.Code(), nil
}

func (c *Client) dockerContainer(ctx context.Context, sid, method, id, fail string) error {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.Docker.Container",
		Version: 1,
		Method:  method,
		Params:  map[string]string{"id": id},
	})
	if err != nil {
		return err
	}
	return env.Fail(fail)
}

func (c *Client) StartContainer(ctx context.Context, sid, id string) error {
	return c.dockerContainer(ctx, sid, "start", id, i18n.T("启动容器失败", "Could not start the container"))
}

func (c *Client) StopContainer(ctx context.Context, sid, id string) error {
	return c.dockerContainer(ctx, sid, "stop", id, i18n.T("停止容器失败", "Could not stop the container"))
}

func (c *Client) DeleteContainer(ctx context.Context, sid, id string) error {
	return c.dockerContainer(ctx, sid, "delete", id, i18n.T("删除容器失败", "Could not delete the container"))
}

// CreateContainer sends profileJSON as the profile parameter, unchanged.
func (c *Client) CreateContainer(ctx context.Context, sid, profileJSON string) error {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.Docker.Container",
		Version: 1,
		Method:  "create",
		Params:  map[string]string{"profile": profileJSON},
	})
	if err != nil {
		return err
	}
	return env.Fail(i18n.T("创建容器失败", "Could not create the container"))
}

func (c *Client) DeleteImage(ctx context.Context, sid, id string) error {
	name, err := jsonArray([]string{id})
	if err != nil {
		return err
	}
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.Docker.Image",
		Version: 1,
		Method:  "delete",
		Params:  map[string]string{"name": name},
	})
	if err != nil {
		return err
	}
	return env.Fail(i18n.T("删除镜像失败", "Could not delete the image"))
}
