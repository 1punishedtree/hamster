package services

import (
	"context"
	"fmt"

	"github.com/15b883/hamster/internal/dsm"
	"github.com/15b883/hamster/internal/i18n"
)

// ContainerRow is one container in the Docker plugin.
type ContainerRow struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// ImageRow is one image.
type ImageRow struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// DockerPage holds both lists. A rejected request fails the whole load.
type DockerPage struct {
	Containers []ContainerRow `json:"containers"`
	Images     []ImageRow     `json:"images"`
}

// Docker is the Docker plugin.
type Docker struct{ core *Core }

func NewDocker(core *Core) *Docker { return &Docker{core: core} }

func (d *Docker) ServiceName() string { return "Docker" }

func (d *Docker) Load(ctx context.Context) (DockerPage, error) {
	client, sid, err := d.core.API()
	if err != nil {
		return DockerPage{}, err
	}
	type containers struct {
		list dsm.ContainerList
		ok   bool
		code int
		err  error
	}
	type images struct {
		list dsm.ImageList
		ok   bool
		code int
		err  error
	}
	containerCh := make(chan containers, 1)
	imageCh := make(chan images, 1)
	go func() {
		list, ok, code, err := client.ListContainers(ctx, sid)
		containerCh <- containers{list, ok, code, err}
	}()
	go func() {
		list, ok, code, err := client.ListImages(ctx, sid)
		imageCh <- images{list, ok, code, err}
	}()
	gotContainers := <-containerCh
	gotImages := <-imageCh
	if gotContainers.err != nil {
		return DockerPage{}, explain(gotContainers.err, i18n.T("加载失败", "Load failed"))
	}
	if gotImages.err != nil {
		return DockerPage{}, explain(gotImages.err, i18n.T("加载失败", "Load failed"))
	}
	if !gotContainers.ok {
		return DockerPage{}, fmt.Errorf(i18n.T("读取容器失败（code=%d）", "Could not read containers (code=%d)"), gotContainers.code)
	}
	if !gotImages.ok {
		return DockerPage{}, fmt.Errorf(i18n.T("读取镜像失败（code=%d）", "Could not read images (code=%d)"), gotImages.code)
	}
	page := DockerPage{
		Containers: make([]ContainerRow, 0, len(gotContainers.list.Containers)),
		Images:     make([]ImageRow, 0, len(gotImages.list.Images)),
	}
	for _, item := range gotContainers.list.Containers {
		title := item.Name
		if title == "" {
			title = item.Ref()
		}
		page.Containers = append(page.Containers, ContainerRow{ID: item.Ref(), Name: title, Status: item.Status})
	}
	for _, item := range gotImages.list.Images {
		title := item.Name
		if title == "" {
			title = item.Ref()
		}
		page.Images = append(page.Images, ImageRow{ID: item.Ref(), Name: title})
	}
	return page, nil
}

func (d *Docker) Start(ctx context.Context, id string) error {
	return d.mutate(ctx, id, func(client *dsm.Client, sid string) error {
		return client.StartContainer(ctx, sid, id)
	})
}

func (d *Docker) Stop(ctx context.Context, id string) error {
	return d.mutate(ctx, id, func(client *dsm.Client, sid string) error {
		return client.StopContainer(ctx, sid, id)
	})
}

func (d *Docker) DeleteContainer(ctx context.Context, id string) error {
	return d.mutate(ctx, id, func(client *dsm.Client, sid string) error {
		return client.DeleteContainer(ctx, sid, id)
	})
}

func (d *Docker) DeleteImage(ctx context.Context, id string) error {
	return d.mutate(ctx, id, func(client *dsm.Client, sid string) error {
		return client.DeleteImage(ctx, sid, id)
	})
}

func (d *Docker) mutate(ctx context.Context, id string, fn func(*dsm.Client, string) error) error {
	if id == "" {
		return nil
	}
	client, sid, err := d.core.API()
	if err != nil {
		return err
	}
	if err := fn(client, sid); err != nil {
		return fmt.Errorf(i18n.T("操作失败：%s", "Operation failed: %s"), explain(err, "").Error())
	}
	return nil
}
