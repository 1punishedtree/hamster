package services

import (
	"context"

	"github.com/15b883/hamster/internal/i18n"
)

// UserRow is one account in the 用户 list.
type UserRow struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Email       string `json:"email"`
	Disabled    bool   `json:"disabled"`
}

// Users is the 用户 plugin.
type Users struct{ core *Core }

func NewUsers(core *Core) *Users { return &Users{core: core} }

func (u *Users) ServiceName() string { return "Users" }

func (u *Users) List(ctx context.Context) ([]UserRow, error) {
	client, sid, err := u.core.API()
	if err != nil {
		return nil, err
	}
	users, err := client.ListUsers(ctx, sid)
	if err != nil {
		return nil, explain(err, i18n.T("加载失败", "Load failed"))
	}
	rows := make([]UserRow, 0, len(users))
	for _, user := range users {
		rows = append(rows, UserRow{
			Name:        user.Name,
			Description: user.Description,
			Email:       user.Email,
			Disabled:    user.Disabled != nil && *user.Disabled,
		})
	}
	return rows, nil
}

// Create sends the name as typed, including surrounding spaces.
func (u *Users) Create(ctx context.Context, name, password string) error {
	client, sid, err := u.core.API()
	if err != nil {
		return err
	}
	if err := client.CreateUser(ctx, sid, name, password, nil, nil, nil); err != nil {
		return explain(err, i18n.T("创建失败", "Create failed"))
	}
	return nil
}

func (u *Users) Delete(ctx context.Context, name string) error {
	client, sid, err := u.core.API()
	if err != nil {
		return err
	}
	if err := client.DeleteUser(ctx, sid, name); err != nil {
		return explain(err, i18n.T("删除失败", "Delete failed"))
	}
	return nil
}
