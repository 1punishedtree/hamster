package dsm

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/15b883/hamster/internal/i18n"
)

// Session is the secret kept in the keychain. The password is never stored.
type Session struct {
	SID       string `json:"sid"`
	Account   string `json:"account"`
	ServerURL string `json:"serverURL,omitempty"`
}

type authData struct {
	SID     string `json:"sid"`
	Account string `json:"account"`
}

// Login posts SYNO.API.Auth v7. The password stays in the form body.
func (c *Client) Login(ctx context.Context, username, password string) (*Session, error) {
	env, err := c.Call(ctx, Request{
		HTTPMethod: "POST",
		API:        "SYNO.API.Auth",
		Version:    7,
		Method:     "login",
		Params: map[string]string{
			"account": username,
			"passwd":  password,
			"session": "FileStation",
			"format":  "sid",
		},
	})
	if err != nil {
		return nil, err
	}
	if !env.Success {
		code := env.Code()
		return nil, &OpError{Code: code, Message: loginMessage(code)}
	}
	var data authData
	if err := DecodeData(env, &data); err != nil || data.SID == "" {
		return nil, ErrInvalidJSON
	}
	account := data.Account
	if account == "" {
		account = username
	}
	return &Session{SID: data.SID, Account: account}, nil
}

func loginMessage(code int) string {
	switch code {
	case 400:
		return i18n.T("用户名或密码错误", "Wrong user name or password")
	case 407:
		return i18n.T("IP 被封锁（尝试次数过多）", "IP blocked (too many attempts)")
	default:
		return i18n.T("登录失败（code=", "Sign-in failed (code=") + strconv.Itoa(code) + i18n.T("）", ")")
	}
}

// Logout ignores every failure, including transport errors.
func (c *Client) Logout(ctx context.Context, sid string) {
	_, _ = c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.API.Auth",
		Version: 7,
		Method:  "logout",
		Params:  map[string]string{"session": "FileStation"},
	})
}

// Probe checks a saved sid with FileStation.Info. A false success is an expired
// session, not a transport failure.
func (c *Client) Probe(ctx context.Context, sid string) (bool, error) {
	env, err := c.Call(ctx, Request{
		SID:     sid,
		API:     "SYNO.FileStation.Info",
		Version: 2,
		Method:  "get",
	})
	if err != nil {
		return false, err
	}
	if !env.Success {
		return false, nil
	}
	if len(env.Data) == 0 || string(env.Data) == "null" {
		return true, nil
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(env.Data, &payload); err != nil {
		return false, ErrInvalidJSON
	}
	return true, nil
}
