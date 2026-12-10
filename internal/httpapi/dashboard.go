package httpapi

import (
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/AmeenKhan12345/Eventrail/web"
)

const missingDashboardMessage = "dashboard UI is not built; run make web-build before building the API binary"

// dashboard serves the embedded Vite build for browser GET/HEAD requests.
type dashboard struct {
	fsys         fs.FS
	cookieSecure bool
}

func newDashboard(fsys fs.FS, cookieSecure bool) *dashboard {
	return &dashboard{fsys: fsys, cookieSecure: cookieSecure}
}

func (d *dashboard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !web.HasIndex(d.fsys) {
		http.Error(w, missingDashboardMessage, http.StatusNotFound)
		return
	}

	setDashboardHeaders(w, d.cookieSecure)

	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" || name == "." {
		d.serveIndex(w, r)
		return
	}

	if d.serveFile(w, r, name) {
		return
	}
	// SPA fallback: client routes like /endpoints are not real files.
	d.serveIndex(w, r)
}

func (d *dashboard) serveIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache")
	d.writeFile(w, r, "index.html")
}

func (d *dashboard) serveFile(w http.ResponseWriter, r *http.Request, name string) bool {
	f, err := d.fsys.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil || stat.IsDir() {
		return false
	}

	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else if name == "index.html" {
		w.Header().Set("Cache-Control", "no-cache")
	}

	d.writeOpened(w, r, name, stat, f)
	return true
}

func (d *dashboard) writeFile(w http.ResponseWriter, r *http.Request, name string) {
	f, err := d.fsys.Open(name)
	if err != nil {
		http.Error(w, missingDashboardMessage, http.StatusNotFound)
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		http.Error(w, missingDashboardMessage, http.StatusNotFound)
		return
	}
	d.writeOpened(w, r, name, stat, f)
}

func (d *dashboard) writeOpened(w http.ResponseWriter, r *http.Request, name string, stat fs.FileInfo, f fs.File) {
	if rs, ok := f.(io.ReadSeeker); ok {
		http.ServeContent(w, r, name, stat.ModTime(), rs)
		return
	}
	// embed.FS files are ReadSeekers; this path is a safety net.
	data, err := io.ReadAll(f)
	if err != nil {
		http.Error(w, "read file", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentTypeFor(name))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func contentTypeFor(name string) string {
	switch {
	case strings.HasSuffix(name, ".html"):
		return "text/html; charset=utf-8"
	case strings.HasSuffix(name, ".js"):
		return "text/javascript; charset=utf-8"
	case strings.HasSuffix(name, ".css"):
		return "text/css; charset=utf-8"
	case strings.HasSuffix(name, ".svg"):
		return "image/svg+xml"
	default:
		return "application/octet-stream"
	}
}

func setDashboardHeaders(w http.ResponseWriter, cookieSecure bool) {
	// style-src includes 'unsafe-inline' because the Vite-built CSS (and any
	// small inline style attributes React may emit) is not hashed into the CSP
	// at build time. script-src does NOT allow 'unsafe-inline': an inline
	// <script> is how XSS usually runs, so scripts must be same-origin files
	// only (the hashed bundles under /assets).
	w.Header().Set("Content-Security-Policy", strings.Join([]string{
		"default-src 'self'",
		"script-src 'self'",
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data:",
		"connect-src 'self'",
		"object-src 'none'",
		"base-uri 'none'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}, "; "))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	if cookieSecure {
		w.Header().Set("Strict-Transport-Security", "max-age=31536000")
	}
}
