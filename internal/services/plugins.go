package services

import "github.com/wailsapp/wails/v3/pkg/application"

// Plugin is one desktop feature: a bound Go service and a frontend folder
// at internal/gui/assets/plugins/<ID>/.
type Plugin struct {
	ID      string
	Title   string
	Nav     bool
	Service application.Service
}

// Plugins is the registration order. Settings is a frontend plugin only:
// it calls Session and does not get a second bound service.
func Plugins(core *Core) []Plugin {
	return []Plugin{
		{ID: "login", Title: "登录", Service: application.NewService(NewSession(core))},
		{ID: "dashboard", Title: "概览", Nav: true, Service: application.NewService(NewDashboard(core))},
		{ID: "files", Title: "文件", Nav: true, Service: application.NewService(NewFiles(core))},
		{ID: "users", Title: "用户", Nav: true, Service: application.NewService(NewUsers(core))},
		{ID: "groups", Title: "群组", Nav: true, Service: application.NewService(NewGroups(core))},
		{ID: "shares", Title: "共享权限", Nav: true, Service: application.NewService(NewShares(core))},
		{ID: "docker", Title: "Docker", Nav: true, Service: application.NewService(NewDocker(core))},
	}
}

// Services is the slice Wails binds.
func Services(core *Core) []application.Service {
	plugins := Plugins(core)
	bound := make([]application.Service, 0, len(plugins))
	for _, plugin := range plugins {
		bound = append(bound, plugin.Service)
	}
	return bound
}
