package dsm

import (
	"fmt"

	"github.com/15b883/hamster/internal/i18n"
)

// OpError is a DSM success:false response. Message is the user-facing text.
type OpError struct {
	Code    int
	Message string
}

func (e *OpError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// HTTPError is a non-2xx response. The body is discarded.
type HTTPError struct {
	Status int
}

func (e *HTTPError) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf(i18n.T("网络错误（HTTP %d）", "Network error (HTTP %d)"), e.Status)
}

// Sentinel failures. Callers map these to short Chinese sentences.
var (
	ErrInvalidURL       = &plainError{"invalid URL"}
	ErrInvalidJSON      = &plainError{"invalid JSON"}
	ErrDownloadTooLarge = &plainError{"download exceeds size limit"}
)

type plainError struct{ text string }

func (e *plainError) Error() string { return e.text }
