package services

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/15b883/hamster/internal/i18n"
)

// bookMIMEs lists the e-book formats the in-app reader can open. The bytes are
// streamed to the renderer through the same token-based asset route as video.
var bookMIMEs = map[string]string{
	".azw":  "application/vnd.amazon.ebook",
	".azw3": "application/vnd.amazon.ebook",
	".epub": "application/epub+zip",
	".mobi": "application/x-mobipocket-ebook",
	".pdf":  "application/pdf",
	".txt":  "text/plain; charset=utf-8",
}

// BookPreviewURL returns an opaque local URL for a supported e-book. The
// session ID stays in Go; the renderer only ever sees the one-hour token.
func (f *Files) BookPreviewURL(_ context.Context, filePath string) (string, error) {
	if filePath == "" || !strings.HasPrefix(filePath, "/") || strings.ContainsRune(filePath, '\x00') {
		return "", errors.New(i18n.T("书籍路径无效", "Invalid book path"))
	}
	contentType, ok := bookMIMEs[strings.ToLower(filepath.Ext(filePath))]
	if !ok {
		return "", errors.New(i18n.T("暂不支持阅读该书籍格式", "This book format is not supported yet"))
	}
	if _, _, err := f.core.API(); err != nil {
		return "", err
	}
	if f.core.media == nil {
		return "", errors.New(i18n.T("书籍阅读不可用", "Book reading is unavailable"))
	}
	return f.core.media.register(filePath, contentType)
}
