package frontend

import (
	_ "embed"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/protocol"
)

//go:embed icon.png
var AppIconPNG []byte

// ResolveDistFS locates the built React renderer directory on disk.
func ResolveDistFS() (fs.FS, string, error) {
	if explicit := os.Getenv("YOMITOMO_FRONTEND_DIST"); explicit != "" {
		if info, err := os.Stat(explicit); err == nil && info.IsDir() {
			return os.DirFS(explicit), explicit, nil
		}
	}
	candidates := []string{}
	if resDir, err := mygo.App.Path(mygo.PathResources); err == nil && resDir != "" {
		candidates = append(candidates, filepath.Join(resDir, "frontend-dist"))
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "frontend-dist"),
			filepath.Join(exeDir, "..", "Resources", "frontend-dist"),
		)
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(wd, "resources", "frontend-dist"),
			filepath.Join(wd, "internal", "frontend", "dist"),
			filepath.Join(wd, "apps", "desktop-mygo", "internal", "frontend", "dist"),
		)
	}
	for _, dir := range candidates {
		if info, err := os.Stat(filepath.Join(dir, "index.html")); err == nil && !info.IsDir() {
			return os.DirFS(dir), dir, nil
		}
	}
	return nil, "", fmt.Errorf("renderer dist not found (run: pnpm --filter @yomitomo/desktop exec vite build --config vite.mygo.config.ts)")
}

// MediaResolver maps article IDs to on-disk source binary paths.
type MediaResolver interface {
	ResolveEbookPath(articleID string) (string, error)
	ResolvePDFPath(articleID string) (string, error)
	ResolvePDFThumbnailPath(articleID string) (string, error)
}

// NewSchemeHandler serves the built React app plus same-origin binary media
// endpoints (/__yomitomo__/ebook/{id}, /__yomitomo__/pdf/{id}, /__yomitomo__/pdf-thumb/{id})
// on the mygo://localhost scheme so CSP 'self' works without base64 overhead.
func NewSchemeHandler(distFS fs.FS, media MediaResolver) http.Handler {
	staticHandler := protocol.FileServer(distFS)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if media != nil && strings.HasPrefix(p, "/__yomitomo__/") {
			serveMedia(w, r, media, strings.TrimPrefix(p, "/__yomitomo__/"))
			return
		}
		staticHandler.ServeHTTP(w, r)
	})
}

func serveMedia(w http.ResponseWriter, r *http.Request, media MediaResolver, rest string) {
	parts := strings.SplitN(rest, "/", 2)
	if len(parts) != 2 || parts[1] == "" {
		http.NotFound(w, r)
		return
	}
	kind, id := parts[0], parts[1]
	if strings.Contains(id, "/") || strings.Contains(id, "..") {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	var (
		filePath    string
		contentType string
		err         error
	)
	switch kind {
	case "ebook":
		filePath, err = media.ResolveEbookPath(id)
		contentType = "application/octet-stream"
	case "pdf":
		filePath, err = media.ResolvePDFPath(id)
		contentType = "application/pdf"
	case "pdf-thumb":
		filePath, err = media.ResolvePDFThumbnailPath(id)
		contentType = "image/jpeg"
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil || filePath == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, filePath)
}
