package assets

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func serve(t *testing.T, method, target string, header http.Header) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Register(mux)
	req := httptest.NewRequest(method, target, nil)
	for k, v := range header {
		req.Header[k] = v
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestStylesheetVersioned(t *testing.T) {
	rec := serve(t, http.MethodGet, StylesheetURL(), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/css") {
		t.Errorf("Content-Type = %q, want text/css", got)
	}
	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Errorf("Cache-Control = %q, want immutable", got)
	}
	if rec.Body.Len() == 0 {
		t.Error("empty stylesheet")
	}
}

func TestUnversionedMustRevalidate(t *testing.T) {
	for _, target := range []string{"/assets/css/output.css", "/assets/css/output.css?v=outdated"} {
		rec := serve(t, http.MethodGet, target, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: status = %d, want %d", target, rec.Code, http.StatusOK)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
			t.Errorf("GET %s: Cache-Control = %q, want no-cache", target, got)
		}
		if rec.Header().Get("ETag") == "" {
			t.Errorf("GET %s: missing ETag", target)
		}
	}
}

func TestNotModified(t *testing.T) {
	etag := serve(t, http.MethodGet, "/assets/css/output.css", nil).Header().Get("ETag")
	rec := serve(t, http.MethodGet, "/assets/css/output.css", http.Header{"If-None-Match": {etag}})
	if rec.Code != http.StatusNotModified {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotModified)
	}
}

func TestNotFound(t *testing.T) {
	for _, target := range []string{
		"/assets/",                // no directory listings
		"/assets/css/",            //
		"/assets/js/",             //
		"/assets/css/globals.css", // sources are not embedded
		"/assets/assets.go",       //
		"/assets/missing.css",     //
	} {
		if rec := serve(t, http.MethodGet, target, nil); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: status = %d, want %d", target, rec.Code, http.StatusNotFound)
		}
	}
}

func TestOnlyGetAndHead(t *testing.T) {
	if rec := serve(t, http.MethodHead, StylesheetURL(), nil); rec.Code != http.StatusOK {
		t.Errorf("HEAD: status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec := serve(t, http.MethodPost, StylesheetURL(), nil); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

// useTempDir switches to a temporary assets directory for one test and restores
// the embedded files afterwards.
func useTempDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range map[string]string{
		"css/output.css":  "body{color:red}",
		"css/globals.css": "@import 'tailwindcss';",
		"js/bundle.js":    "console.log(1)",
		"static/theme.js": "// theme",
		"assets.go":       "package assets",
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := UseDir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dir = "" })
	return root
}

func TestUseDirRejectsMissingStylesheet(t *testing.T) {
	if err := UseDir(t.TempDir()); err == nil {
		t.Fatal("UseDir accepted a directory without css/output.css")
	}
	if dir != "" {
		t.Fatalf("dir = %q after a failed UseDir, want unchanged", dir)
	}
}

func TestDirServesFreshFiles(t *testing.T) {
	root := useTempDir(t)
	if got := StylesheetURL(); got != "/assets/css/output.css" {
		t.Fatalf("StylesheetURL() = %q, want no version", got)
	}

	rec := serve(t, http.MethodGet, StylesheetURL(), nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "body{color:red}" {
		t.Fatalf("status = %d, body = %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}

	// A rebuild by the watcher shows up without a restart.
	if err := os.WriteFile(filepath.Join(root, "css", "output.css"), []byte("body{color:blue}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := serve(t, http.MethodGet, StylesheetURL(), nil).Body.String(); got != "body{color:blue}" {
		t.Errorf("body after rebuild = %q, want the new content", got)
	}

	for _, target := range []string{"/assets/js/bundle.js", ThemeScriptURL()} {
		if rec := serve(t, http.MethodGet, target, nil); rec.Code != http.StatusOK {
			t.Errorf("GET %s: status = %d, want %d", target, rec.Code, http.StatusOK)
		}
	}
}

func TestDirNotFound(t *testing.T) {
	useTempDir(t)
	for _, target := range []string{
		"/assets/",
		"/assets/css/",
		"/assets/js/",
		"/assets/css/globals.css", // sources stay private in development too
		"/assets/assets.go",
		"/assets/js/missing.js",
	} {
		if rec := serve(t, http.MethodGet, target, nil); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: status = %d, want %d", target, rec.Code, http.StatusNotFound)
		}
	}
	// Path traversal: ServeMux may redirect to the cleaned path (which then 404s);
	// what matters is that the source file is never delivered.
	for _, target := range []string{
		"/assets/js/../css/globals.css",
		"/assets/js/%2e%2e/css/globals.css",
		"/assets/js/..%2fcss/globals.css",
	} {
		if rec := serve(t, http.MethodGet, target, nil); rec.Code == http.StatusOK || strings.Contains(rec.Body.String(), "tailwindcss") {
			t.Errorf("GET %s: status = %d, source file served", target, rec.Code)
		}
	}
}

func TestThemeScriptVersioned(t *testing.T) {
	rec := serve(t, http.MethodGet, ThemeScriptURL(), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/javascript") {
		t.Errorf("Content-Type = %q, want text/javascript", got)
	}
	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Errorf("Cache-Control = %q, want immutable", got)
	}
	if !strings.Contains(rec.Body.String(), "data-theme-toggle") {
		t.Error("body is not the theme script")
	}
}
