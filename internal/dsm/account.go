package dsm

import (
	"context"
	"encoding/json"

	"github.com/15b883/hamster/internal/i18n"
)

// User is one DSM local account.
type User struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Email       string   `json:"email"`
	Disabled    *bool    `json:"disabled"`
	Groups      []string `json:"groups"`
}

// Group is one DSM local group.
type Group struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Users       []string `json:"users"`
}

func (c *Client) ListUsers(ctx context.Context, sid string) ([]User, error) {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.Core.User",
		Version: 1,
		Method:  "list",
		Params:  map[string]string{"additional": `["all"]`},
	})
	if err != nil {
		return nil, err
	}
	if err := env.Fail(i18n.T("读取用户列表失败", "Could not load users")); err != nil {
		return nil, err
	}
	return RequiredList[User](env, "users")
}

// CreateUser posts a user object. Nil optional fields are omitted.
func (c *Client) CreateUser(ctx context.Context, sid, name, password string, description, email *string, groups []string) error {
	user := map[string]any{
		"name":     name,
		"password": password,
	}
	if description != nil {
		user["description"] = *description
	}
	if email != nil {
		user["email"] = *email
	}
	if groups != nil {
		user["groups"] = groups
	}
	return c.postUserObject(ctx, sid, "create", "", user, i18n.T("创建用户失败", "Could not create the user"))
}

// UpdateUser posts only the fields that were provided. An empty password is omitted.
func (c *Client) UpdateUser(ctx context.Context, sid, name string, description, email, password *string, disabled *bool, groups []string) error {
	user := map[string]any{}
	if description != nil {
		user["description"] = *description
	}
	if email != nil {
		user["email"] = *email
	}
	if password != nil && *password != "" {
		user["password"] = *password
	}
	if disabled != nil {
		user["disabled"] = *disabled
	}
	if groups != nil {
		user["groups"] = groups
	}
	return c.postUserObject(ctx, sid, "set", name, user, i18n.T("更新用户失败", "Could not update the user"))
}

func (c *Client) postUserObject(ctx context.Context, sid, method, name string, user map[string]any, fail string) error {
	raw, err := json.Marshal(user)
	if err != nil {
		raw = []byte("{}")
	}
	params := map[string]string{"user": string(raw)}
	if name != "" {
		params["name"] = name
	}
	env, err := c.Call(ctx, Request{
		SID:        sid,
		HTTPMethod: "POST",
		API:        "SYNO.Core.User",
		Version:    1,
		Method:     method,
		Params:     params,
	})
	if err != nil {
		return err
	}
	return env.Fail(fail)
}

func (c *Client) DeleteUser(ctx context.Context, sid, name string) error {
	env, err := c.Call(ctx, Request{
		SID:        sid,
		HTTPMethod: "POST",
		API:        "SYNO.Core.User",
		Version:    1,
		Method:     "delete",
		Params:     map[string]string{"name": name},
	})
	if err != nil {
		return err
	}
	return env.Fail(i18n.T("删除用户失败", "Could not delete the user"))
}

func (c *Client) ListGroups(ctx context.Context, sid string) ([]Group, error) {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.Core.Group",
		Version: 1,
		Method:  "list",
		Params:  map[string]string{"additional": `["all"]`},
	})
	if err != nil {
		return nil, err
	}
	if err := env.Fail(i18n.T("读取群组列表失败", "Could not load groups")); err != nil {
		return nil, err
	}
	return RequiredList[Group](env, "groups")
}

func (c *Client) SetGroupUsers(ctx context.Context, sid, name string, users []string) error {
	if users == nil {
		users = []string{}
	}
	raw, err := json.Marshal(map[string]any{"users": users})
	if err != nil {
		raw = []byte("{}")
	}
	env, err := c.Call(ctx, Request{
		SID:        sid,
		HTTPMethod: "POST",
		API:        "SYNO.Core.Group",
		Version:    1,
		Method:     "set",
		Params: map[string]string{
			"name":  name,
			"group": string(raw),
		},
	})
	if err != nil {
		return err
	}
	return env.Fail(i18n.T("更新群组成员失败", "Could not update group members"))
}
