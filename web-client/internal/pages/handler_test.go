package pages

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/mbadres/open-diocese/web-client/assets"
	"github.com/mbadres/open-diocese/web-client/internal/appinfo"
)

var testInfo = appinfo.Info{Name: "Pachomius", Version: "1.2.3", Env: appinfo.Development}

var maxID = uuid.MustParse("6f1c2a9e-3b4d-4c1a-9e2f-1a2b3c4d5e01")

// fakePersons is an in-memory PersonsService; err, if set, is returned by every call.
type fakePersons struct {
	persons []Person
	err     error
}

var _ PersonsService = (*fakePersons)(nil)

func (f *fakePersons) List(context.Context) ([]Person, error) {
	return f.persons, f.err
}

func (f *fakePersons) Get(_ context.Context, id uuid.UUID) (Person, error) {
	if f.err != nil {
		return Person{}, f.err
	}
	for _, p := range f.persons {
		if p.ID == id {
			return p, nil
		}
	}
	return Person{}, ErrNotFound
}

func get(t *testing.T, svc PersonsService, path string) *httptest.ResponseRecorder {
	t.Helper()
	return getWith(t, testInfo, svc, path)
}

func getWith(t *testing.T, info appinfo.Info, svc PersonsService, path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Register(mux, info, svc)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func sample() *fakePersons {
	return &fakePersons{persons: []Person{{ID: maxID, GivenName: "Max", FamilyName: "Mustermann"}}}
}

func wantHTML(t *testing.T, rec *httptest.ResponseRecorder, contains ...string) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	body := rec.Body.String()
	for _, s := range contains {
		if !strings.Contains(body, s) {
			t.Errorf("body does not contain %q", s)
		}
	}
}

func TestHomePage(t *testing.T) {
	// The home page must not depend on the API: a failing service must not matter.
	rec := get(t, &fakePersons{err: errors.New("api down")}, "/")
	wantHTML(t, rec, assets.StylesheetURL(), `href="/persons"`)
}

func TestUnknownPath(t *testing.T) {
	if rec := get(t, sample(), "/nope"); rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestPersonsPage(t *testing.T) {
	wantHTML(t, get(t, sample(), "/persons"), "Max", "Mustermann", `href="/persons/`+maxID.String()+`"`)
}

func TestPersonsPageEmpty(t *testing.T) {
	wantHTML(t, get(t, &fakePersons{}, "/persons"), "No persons yet.")
}

func TestPersonPage(t *testing.T) {
	wantHTML(t, get(t, sample(), "/persons/"+maxID.String()), "Max Mustermann", maxID.String())
}

func TestPersonPageEscapesData(t *testing.T) {
	svc := &fakePersons{persons: []Person{{ID: maxID, GivenName: "<script>x</script>"}}}
	rec := get(t, svc, "/persons/"+maxID.String())
	if strings.Contains(rec.Body.String(), "<script>x</script>") {
		t.Error("person data is not HTML-escaped")
	}
}

func TestPersonPageNotFound(t *testing.T) {
	for _, path := range []string{
		"/persons/00000000-0000-4000-8000-000000000000", // unknown ID
		"/persons/not-a-uuid",                           // invalid ID
	} {
		if rec := get(t, sample(), path); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: status = %d, want %d", path, rec.Code, http.StatusNotFound)
		}
	}
}

func TestServerErrorHidesDetails(t *testing.T) {
	svc := &fakePersons{err: errors.New("secret internal detail")}
	for _, path := range []string{"/persons", "/persons/" + maxID.String()} {
		rec := get(t, svc, path)
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("GET %s: status = %d, want %d", path, rec.Code, http.StatusInternalServerError)
		}
		if strings.Contains(rec.Body.String(), "secret") {
			t.Errorf("GET %s: response leaks the internal error", path)
		}
	}
}

func TestAppInfoOnEveryPage(t *testing.T) {
	for _, path := range []string{"/", "/persons", "/persons/" + maxID.String()} {
		rec := get(t, sample(), path)
		wantHTML(t, rec, "· Pachomius</title>", "Version 1.2.3", "development")
		if strings.Contains(rec.Body.String(), appinfo.DefaultName) {
			t.Errorf("GET %s: default name rendered instead of APP_NAME", path)
		}
	}
}

func TestDarkModeToggle(t *testing.T) {
	rec := get(t, sample(), "/")
	wantHTML(t, rec, `data-theme-toggle`, `aria-pressed="false"`, `aria-label="Dark mode"`)
	body := rec.Body.String()
	script := strings.Index(body, `<script src="`+assets.ThemeScriptURL()+`"`)
	if script < 0 {
		t.Fatal("theme script not included")
	}
	// It must run in <head>, before the body is painted.
	if head := strings.Index(body, "</head>"); script > head {
		t.Error("theme script is not in <head>")
	}
	if strings.Contains(body[script:strings.Index(body[script:], ">")+script], "defer") {
		t.Error("theme script must not be deferred")
	}
}

// Patterns that the Content-Security-Policy (internal/security) blocks.
var (
	scriptTag     = regexp.MustCompile(`<script[^>]*>([^<]*)</script>`)
	styleAttr     = regexp.MustCompile(`\sstyle=`)
	handlerAttr   = regexp.MustCompile(`\son[a-z]+=`)
	javascriptURL = regexp.MustCompile(`(?i)(href|src|action)="javascript:`)
)

// The CSP forbids inline scripts, style attributes and event handler attributes.
// A component that renders one would silently break in the browser; this test fails
// instead. Fix by moving code into a file under assets/static/, or adapt the policy.
func TestPagesAreCSPCompatible(t *testing.T) {
	svc := sample()
	for _, path := range []string{"/", "/persons", "/persons/" + maxID.String()} {
		body := get(t, svc, path).Body.String()
		scripts := scriptTag.FindAllStringSubmatch(body, -1)
		if len(scripts) == 0 {
			t.Errorf("GET %s: no <script> found, test pattern outdated?", path)
		}
		for _, m := range scripts {
			if !strings.Contains(m[0], ` src="/`) || strings.TrimSpace(m[1]) != "" {
				t.Errorf("GET %s: inline or external-origin script: %s", path, m[0])
			}
		}
		if strings.Count(body, "<script") != len(scripts) {
			t.Errorf("GET %s: unexpected <script> markup", path)
		}
		for name, re := range map[string]*regexp.Regexp{
			"style attribute":         styleAttr,
			"event handler attribute": handlerAttr,
			"javascript: URL":         javascriptURL,
		} {
			if loc := re.FindStringIndex(body); loc != nil {
				t.Errorf("GET %s: %s blocked by the CSP near %q", path, name, body[loc[0]:min(loc[1]+40, len(body))])
			}
		}
	}
}

func TestVersionShownOutsideProduction(t *testing.T) {
	for _, env := range []appinfo.Env{appinfo.Development, appinfo.Staging} {
		info := appinfo.Info{Name: "Pachomius", Version: "1.2.3", Env: env}
		wantHTML(t, getWith(t, info, sample(), "/"), "Version 1.2.3 · "+string(env))
	}
}

func TestVersionHiddenInProduction(t *testing.T) {
	info := appinfo.Info{Name: "Pachomius", Version: "1.2.3", Env: appinfo.Production}
	rec := getWith(t, info, sample(), "/")
	wantHTML(t, rec, "Pachomius")
	for _, leak := range []string{"1.2.3", "Version", "production"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("production page contains %q", leak)
		}
	}
}
