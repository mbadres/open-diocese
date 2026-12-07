// Package assets serves the built static files (CSS, JS) under /assets/.
//
// By default the files are embedded in the binary. For development, UseDir switches
// to reading them from disk, so the output of the watchers shows up without a rebuild.
package assets

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"strings"
)

const stylesheet = "css/output.css"

// files holds only build output; the CSS sources (globals.css etc.) stay out of the binary.
// Building fails if `go generate ./...` has not produced these files yet.
// Keep in sync with servable.
//
//go:embed css/output.css js
var files embed.FS

// hashes maps every embedded file (e.g. "css/output.css") to a short hash of its content.
// The embedded files never change at runtime, so they are hashed once at startup.
var hashes = mustHash(files)

// stylesheetURL fails at startup (and in every test) if the stylesheet is not embedded.
var stylesheetURL = mustURL(stylesheet)

// dir is the directory set by UseDir; empty means the embedded files are served.
// It is set once at startup, before the server handles requests.
var dir string

// UseDir serves the files from dir on disk instead of the embedded copies.
// Meant for development only: nothing is cached, so every reload shows the latest build.
// Call it at startup, before Register and before any page is rendered.
func UseDir(path string) error {
	info, err := fs.Stat(os.DirFS(path), stylesheet)
	if err != nil {
		return fmt.Errorf("assets dir %q: %w", path, err)
	}
	if info.IsDir() {
		return fmt.Errorf("assets dir %q: %s is a directory", path, stylesheet)
	}
	dir = path
	return nil
}

// StylesheetURL returns the URL of the compiled Tailwind stylesheet.
// For embedded files it carries a content hash (?v=…), so browsers may cache it forever.
func StylesheetURL() string {
	if dir != "" {
		return "/assets/" + stylesheet
	}
	return stylesheetURL
}

// Register serves the files under /assets/. Directories and sources are never served.
//
// Embedded files: requests carrying the current content hash (?v=<hash>, as produced by
// StylesheetURL) are cached for a year; all others must revalidate via ETag, so a browser
// never keeps an outdated file after a deployment.
//
// Files from UseDir: always served fresh (Cache-Control: no-store).
func Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /assets/{path...}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("path")
		if dir != "" {
			serveFromDir(w, r, name)
			return
		}
		hash, ok := hashes[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("ETag", `"`+hash+`"`)
		if r.URL.Query().Get("v") == hash {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		// ServeFileFS sets Content-Type and answers If-None-Match with 304.
		http.ServeFileFS(w, r, files, name)
	})
}

func serveFromDir(w http.ResponseWriter, r *http.Request, name string) {
	fsys := os.DirFS(dir)
	// fs.ValidPath rejects "..", absolute paths and empty names.
	if !servable(name) || !fs.ValidPath(name) {
		http.NotFound(w, r)
		return
	}
	info, err := fs.Stat(fsys, name)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFileFS(w, r, fsys, name)
}

// servable mirrors the go:embed pattern, so development serves exactly what production does.
func servable(name string) bool {
	return name == stylesheet || strings.HasPrefix(name, "js/")
}

func mustHash(fsys fs.FS) map[string]string {
	m := map[string]string{}
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(fsys, name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		m[name] = hex.EncodeToString(sum[:8])
		return nil
	})
	if err != nil {
		panic(fmt.Sprintf("assets: hash embedded files: %v", err))
	}
	return m
}

func mustURL(name string) string {
	hash, ok := hashes[name]
	if !ok {
		panic(fmt.Sprintf("assets: %q is not embedded", name))
	}
	return "/assets/" + name + "?v=" + hash
}
