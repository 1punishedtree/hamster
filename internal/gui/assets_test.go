package gui

import "testing"

func TestEmbeddedPlugins(t *testing.T) {
	required := []string{
		"assets/index.html",
		"assets/app.css",
		"assets/app.js",
	}
	for _, id := range []string{"login", "dashboard", "files", "users", "groups", "shares", "docker", "settings"} {
		required = append(required,
			"assets/plugins/"+id+"/"+id+".js",
			"assets/plugins/"+id+"/"+id+".css",
		)
	}
	for _, name := range required {
		if _, err := Assets.ReadFile(name); err != nil {
			t.Errorf("missing embedded file %s: %v", name, err)
		}
	}
}
