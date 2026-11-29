package dsm

import (
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Config is the remembered NAS address. JSON keys match the Swift DSMConfig blob.
type Config struct {
	Host                     string `json:"host"`
	Port                     int    `json:"port"`
	HTTPS                    bool   `json:"https"`
	TrustInvalidCertificates bool   `json:"trustInvalidCertificates"`
}

// BaseURL is scheme://host:port with no path and no trailing slash.
// A host containing whitespace is rejected. An empty host is kept, matching
// URL(string:) on "https://:5001".
func (c Config) BaseURL() (string, error) {
	if strings.ContainsAny(c.Host, " \t\r\n") {
		return "", ErrInvalidURL
	}
	scheme := "http"
	if c.HTTPS {
		scheme = "https"
	}
	u := url.URL{
		Scheme: scheme,
		Host:   net.JoinHostPort(c.Host, strconv.Itoa(c.Port)),
	}
	return u.String(), nil
}

// EntryURL is the single DSM WebAPI endpoint.
func (c Config) EntryURL() (string, error) {
	base, err := c.BaseURL()
	if err != nil {
		return "", err
	}
	return base + "/webapi/entry.cgi", nil
}
