package services

import (
	"context"

	"github.com/15b883/hamster/internal/dsm"
	"github.com/15b883/hamster/internal/i18n"
)

// ShareRow is one shared folder.
type ShareRow struct {
	Name    string `json:"name"`
	VolPath string `json:"volPath"`
}

// SharePage is the account lists plus the folders.
type SharePage struct {
	Shares []ShareRow `json:"shares"`
	Users  []string   `json:"users"`
	Groups []string   `json:"groups"`
}

// Shares is the 共享权限 plugin.
type Shares struct{ core *Core }

func NewShares(core *Core) *Shares { return &Shares{core: core} }

func (s *Shares) ServiceName() string { return "Shares" }

func (s *Shares) Load(ctx context.Context) (SharePage, error) {
	client, sid, err := s.core.API()
	if err != nil {
		return SharePage{}, err
	}
	type shareRes struct {
		rows []ShareRow
		err  error
	}
	type nameRes struct {
		names []string
		err   error
	}
	sharesCh := make(chan shareRes, 1)
	usersCh := make(chan nameRes, 1)
	groupsCh := make(chan nameRes, 1)
	go func() {
		list, err := client.ListCoreShares(ctx, sid)
		rows := make([]ShareRow, 0, len(list))
		for _, share := range list {
			rows = append(rows, ShareRow{Name: share.Name, VolPath: share.VolPath})
		}
		sharesCh <- shareRes{rows: rows, err: err}
	}()
	go func() {
		list, err := client.ListUsers(ctx, sid)
		names := make([]string, 0, len(list))
		for _, user := range list {
			names = append(names, user.Name)
		}
		usersCh <- nameRes{names: names, err: err}
	}()
	go func() {
		list, err := client.ListGroups(ctx, sid)
		names := make([]string, 0, len(list))
		for _, group := range list {
			names = append(names, group.Name)
		}
		groupsCh <- nameRes{names: names, err: err}
	}()
	shares := <-sharesCh
	users := <-usersCh
	groups := <-groupsCh
	for _, err := range []error{shares.err, users.err, groups.err} {
		if err != nil {
			return SharePage{}, explain(err, i18n.T("加载失败", "Load failed"))
		}
	}
	return SharePage{Shares: shares.rows, Users: users.names, Groups: groups.names}, nil
}

// Permissions reads RW/RO/NA for one account across every share.
// kind is "local_user" or "local_group".
func (s *Shares) Permissions(ctx context.Context, kind, account string) (map[string]string, error) {
	client, sid, err := s.core.API()
	if err != nil {
		return nil, err
	}
	shares, err := client.ListCoreShares(ctx, sid)
	if err != nil {
		return nil, explain(err, i18n.T("读取权限失败", "Could not read permissions"))
	}
	out := map[string]string{}
	for _, share := range shares {
		items, err := client.ListSharePermissions(ctx, sid, share.Name, kind, 0, 200)
		if err != nil {
			return nil, explain(err, i18n.T("读取权限失败", "Could not read permissions"))
		}
		value := "na"
		for _, item := range items {
			if item.Name == account {
				value = dsm.PermissionValue(item)
				break
			}
		}
		out[share.Name] = value
	}
	return out, nil
}

// Set writes one share's permission immediately. The UI ignores the error.
func (s *Shares) Set(ctx context.Context, share, kind, account, permission string) error {
	client, sid, err := s.core.API()
	if err != nil {
		return err
	}
	if err := client.SetSharePermission(ctx, sid, share, account, kind, permission); err != nil {
		return explain(err, i18n.T("设置共享权限失败", "Could not set share permissions"))
	}
	return nil
}
