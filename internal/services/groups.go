package services

import (
	"context"
	"sort"

	"github.com/15b883/hamster/internal/i18n"
)

// GroupRow is a group and its current members.
type GroupRow struct {
	Name  string   `json:"name"`
	Users []string `json:"users"`
}

// GroupPage is the 群组 screen: every group and every user.
type GroupPage struct {
	Groups []GroupRow `json:"groups"`
	Users  []string   `json:"users"`
}

// Groups is the 群组 plugin.
type Groups struct{ core *Core }

func NewGroups(core *Core) *Groups { return &Groups{core: core} }

func (g *Groups) ServiceName() string { return "Groups" }

func (g *Groups) Load(ctx context.Context) (GroupPage, error) {
	client, sid, err := g.core.API()
	if err != nil {
		return GroupPage{}, err
	}
	type result struct {
		groups []GroupRow
		users  []string
		err    error
	}
	groupCh := make(chan result, 1)
	userCh := make(chan result, 1)
	go func() {
		list, err := client.ListGroups(ctx, sid)
		rows := make([]GroupRow, 0, len(list))
		for _, group := range list {
			users := group.Users
			if users == nil {
				users = []string{}
			}
			rows = append(rows, GroupRow{Name: group.Name, Users: users})
		}
		groupCh <- result{groups: rows, err: err}
	}()
	go func() {
		list, err := client.ListUsers(ctx, sid)
		names := make([]string, 0, len(list))
		for _, user := range list {
			names = append(names, user.Name)
		}
		userCh <- result{users: names, err: err}
	}()
	groups := <-groupCh
	users := <-userCh
	if err := groups.err; err != nil {
		return GroupPage{}, explain(err, i18n.T("加载失败", "Load failed"))
	}
	if err := users.err; err != nil {
		return GroupPage{}, explain(err, i18n.T("加载失败", "Load failed"))
	}
	if groups.groups == nil {
		groups.groups = []GroupRow{}
	}
	if users.users == nil {
		users.users = []string{}
	}
	return GroupPage{Groups: groups.groups, Users: users.users}, nil
}

// Save replaces the member list. Names are sorted before they are sent.
func (g *Groups) Save(ctx context.Context, name string, users []string) error {
	client, sid, err := g.core.API()
	if err != nil {
		return err
	}
	if users == nil {
		users = []string{}
	}
	sorted := append([]string(nil), users...)
	sort.Strings(sorted)
	if err := client.SetGroupUsers(ctx, sid, name, sorted); err != nil {
		return explain(err, i18n.T("保存失败", "Save failed"))
	}
	return nil
}
