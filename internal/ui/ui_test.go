package ui

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func testFS() fs.FS {
	return fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte("<!doctype html><div id=\"root\"></div>")},
		"favicon.svg":   &fstest.MapFile{Data: []byte("<svg></svg>")},
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log('ok')")},
	}
}

func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestApplicationRoutesServeIndex(t *testing.T) {
	h := New(testFS())
	for _, target := range []string{"/", "/workloads", "/namespace/prod"} {
		rec := get(t, h, target)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: got status %d", target, rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
			t.Fatalf("GET %s: content type %q", target, got)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
			t.Fatalf("GET %s: cache control %q", target, got)
		}
	}
}

func TestStaticFiles(t *testing.T) {
	h := New(testFS())
	rec := get(t, h, "/assets/app.js")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "console.log") {
		t.Fatalf("asset response: status=%d body=%q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("asset cache control %q", got)
	}
	rec = get(t, h, "/favicon.svg")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("favicon response: status=%d type=%q", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestMissingAssetDoesNotFallBack(t *testing.T) {
	rec := get(t, New(testFS()), "/assets/missing.js")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset: got status %d", rec.Code)
	}
}

func TestOnlyGetAndHead(t *testing.T) {
	rec := httptest.NewRecorder()
	New(testFS()).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: got status %d", rec.Code)
	}
	if got := rec.Header().Get("Allow"); got != "GET, HEAD" {
		t.Fatalf("POST: Allow %q", got)
	}
}
