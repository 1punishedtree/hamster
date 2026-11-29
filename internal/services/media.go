package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/15b883/hamster/internal/i18n"
)

const (
	mediaPreviewPrefix = "/__hamster/media/"
	mediaPreviewTTL    = time.Hour
)

type mediaPreview struct {
	path      string
	mime      string
	expiresAt time.Time
}

type mediaPreviewRegistry struct {
	core *Core
	mu   sync.Mutex
	urls map[string]mediaPreview
}

func newMediaPreviewRegistry(core *Core) *mediaPreviewRegistry {
	return &mediaPreviewRegistry{core: core, urls: make(map[string]mediaPreview)}
}

func (p *mediaPreviewRegistry) register(filePath, contentType string) (string, error) {
	if p == nil || p.core == nil || filePath == "" || !strings.HasPrefix(filePath, "/") || contentType == "" {
		return "", errors.New(i18n.T("视频预览路径无效", "Invalid video preview path"))
	}
	tokenBytes := make([]byte, 24)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", errors.New(i18n.T("无法创建视频预览", "Could not create the video preview"))
	}
	token := hex.EncodeToString(tokenBytes)
	now := time.Now()
	p.mu.Lock()
	for key, entry := range p.urls {
		if now.After(entry.expiresAt) {
			delete(p.urls, key)
		}
	}
	p.urls[token] = mediaPreview{path: filePath, mime: contentType, expiresAt: now.Add(mediaPreviewTTL)}
	p.mu.Unlock()
	return mediaPreviewPrefix + token, nil
}

func (p *mediaPreviewRegistry) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := strings.TrimPrefix(r.URL.Path, mediaPreviewPrefix)
	if token == "" || strings.Contains(token, "/") {
		http.NotFound(w, r)
		return
	}

	p.mu.Lock()
	entry, ok := p.urls[token]
	if ok && time.Now().After(entry.expiresAt) {
		delete(p.urls, token)
		ok = false
	}
	p.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}

	client, sid, err := p.core.API()
	if err != nil {
		http.Error(w, "NAS session unavailable", http.StatusUnauthorized)
		return
	}
	downloadURL, err := client.DownloadURL(sid, []string{entry.path})
	if err != nil {
		http.Error(w, "media request failed", http.StatusBadGateway)
		return
	}
	response, err := client.DownloadStream(r.Context(), downloadURL, r.Header.Get("Range"))
	if err != nil {
		http.Error(w, "media request failed", http.StatusBadGateway)
		return
	}
	defer response.Body.Close()

	copyMediaHeader(w.Header(), response.Header, "Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified")
	w.Header().Set("Content-Type", entry.mime)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusPartialContent {
		w.WriteHeader(response.StatusCode)
		return
	}
	w.WriteHeader(response.StatusCode)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.Copy(w, response.Body)
}

func copyMediaHeader(dst, src http.Header, names ...string) {
	for _, name := range names {
		if value := src.Get(name); value != "" {
			dst.Set(name, value)
		}
	}
}

// AssetHandler keeps video bytes on the local Wails asset origin and streams
// DSM responses through Go so the session ID is never exposed to the renderer.
func AssetHandler(core *Core, assets http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, mediaPreviewPrefix) {
			if core == nil || core.media == nil {
				http.NotFound(w, r)
				return
			}
			core.media.ServeHTTP(w, r)
			return
		}
		if assets == nil {
			http.NotFound(w, r)
			return
		}
		assets.ServeHTTP(w, r)
	})
}
