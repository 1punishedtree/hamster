package dsm

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/15b883/hamster/internal/i18n"
)

// Request is one call to /webapi/entry.cgi.
// HTTPMethod is the verb ("GET" or "POST"). Method is the DSM method name.
type Request struct {
	SID        string
	HTTPMethod string
	API        string
	Version    int
	Method     string
	Params     map[string]string
}

// Envelope is the DSM JSON wrapper. Data is left raw so callers can decode it.
type Envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *struct {
		Code int `json:"code"`
	} `json:"error"`
}

// Code is the DSM error code, or -1 when the body omitted it.
func (e Envelope) Code() int {
	if e.Error == nil {
		return -1
	}
	return e.Error.Code
}

// Fail returns nil when the call succeeded, otherwise an OpError whose text
// is prefix plus the code.
func (e Envelope) Fail(prefix string) error {
	if e.Success {
		return nil
	}
	code := e.Code()
	return &OpError{Code: code, Message: prefix + i18n.T("（code=", " (code=") + strconv.Itoa(code) + i18n.T("）", ")")}
}

// Client talks to one NAS. It does not keep a cookie jar: auth is the _sid parameter.
type Client struct {
	Config   Config
	HTTP     *http.Client
	Endpoint string // full entry.cgi URL; tests inject this
}

// NewClient builds a client. Self-signed certificates are accepted only when
// the config asks for it, and only matter for HTTPS.
func NewClient(cfg Config) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if cfg.HTTPS && cfg.TrustInvalidCertificates {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // explicit user opt-in
	}
	return &Client{
		Config: cfg,
		HTTP: &http.Client{
			Transport: transport,
			Timeout:   60 * time.Second,
		},
	}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

func (c *Client) entry() (string, error) {
	if c.Endpoint != "" {
		return c.Endpoint, nil
	}
	return c.Config.EntryURL()
}

// Pairs is the parameter list in the order DSM receives it.
// Extra params are sorted so tests are stable; DSM does not care about order.
func (r Request) Pairs() [][2]string {
	items := [][2]string{
		{"api", r.API},
		{"version", strconv.Itoa(r.Version)},
		{"method", r.Method},
	}
	if r.SID != "" {
		items = append(items, [2]string{"_sid", r.SID})
	}
	if len(r.Params) == 0 {
		return items
	}
	keys := make([]string, 0, len(r.Params))
	for key := range r.Params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		items = append(items, [2]string{key, r.Params[key]})
	}
	return items
}

// EncodeForm percent-encodes a parameter list the way the Swift POST body does.
// Go's QueryEscape turns spaces into '+'; DSM and the Swift client want %20,
// while a real plus sign must stay %2B.
func EncodeForm(items [][2]string) string {
	var b strings.Builder
	for i, item := range items {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(escapeForm(item[0]))
		b.WriteByte('=')
		b.WriteString(escapeForm(item[1]))
	}
	return b.String()
}

func escapeForm(value string) string {
	return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
}

// Do sends the request and returns the raw body of a 2xx response.
func (c *Client) Do(ctx context.Context, req Request) ([]byte, error) {
	httpReq, err := c.rawRequest(ctx, req)
	if err != nil {
		return nil, err
	}
	res, err := c.httpClient().Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, res.Body)
		return nil, &HTTPError{Status: res.StatusCode}
	}
	return io.ReadAll(res.Body)
}

// Call decodes a DSM envelope. It does not check Success.
func (c *Client) Call(ctx context.Context, req Request) (Envelope, error) {
	body, err := c.Do(ctx, req)
	if err != nil {
		return Envelope{}, err
	}
	var env Envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return Envelope{}, ErrInvalidJSON
	}
	return env, nil
}

func (c *Client) rawRequest(ctx context.Context, req Request) (*http.Request, error) {
	endpoint, err := c.entry()
	if err != nil {
		return nil, ErrInvalidURL
	}
	form := EncodeForm(req.Pairs())
	method := strings.ToUpper(req.HTTPMethod)
	if method == "" {
		method = http.MethodGet
	}
	var httpReq *http.Request
	if method == http.MethodPost {
		httpReq, err = http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form))
		if err != nil {
			return nil, err
		}
		httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	} else {
		joiner := "?"
		if strings.Contains(endpoint, "?") {
			joiner = "&"
		}
		httpReq, err = http.NewRequestWithContext(ctx, http.MethodGet, endpoint+joiner+form, nil)
		if err != nil {
			return nil, err
		}
	}
	httpReq.Header.Set("Cache-Control", "no-cache")
	return httpReq, nil
}

// DecodeData unmarshals envelope data. A missing or null data payload yields ok=false.
func DecodeData(env Envelope, dest any) error {
	if len(env.Data) == 0 || bytes.Equal(bytes.TrimSpace(env.Data), []byte("null")) {
		return errNoData
	}
	if err := json.Unmarshal(env.Data, dest); err != nil {
		return ErrInvalidJSON
	}
	return nil
}

var errNoData = &plainError{"no data"}

// DataMissing reports whether DecodeData failed because the payload was absent.
func DataMissing(err error) bool {
	return err == errNoData
}
