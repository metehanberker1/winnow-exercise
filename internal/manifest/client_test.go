package manifest_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/winnow/device-agent/internal/manifest"
)

func makeTestServer(t *testing.T, statusCode int, body interface{}, eTag string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if eTag != "" {
			w.Header().Set("ETag", eTag)
		}
		w.WriteHeader(statusCode)
		if body != nil {
			json.NewEncoder(w).Encode(body)
		}
	}))
}

func TestGetManifest_200(t *testing.T) {
	expected := manifest.DeviceContentManifestResponseV2{
		Groups: map[string]manifest.ManifestItem{
			"icons": {
				Items: []manifest.ContentItem{
					{Name: "icon-1.png", URI: "http://example.com/icon-1.png", ETag: "item-etag-1"},
				},
			},
		},
	}
	srv := makeTestServer(t, http.StatusOK, expected, "server-etag-1")
	defer srv.Close()

	client := manifest.NewHTTPClient(srv.URL, "test-token")
	got, newETag, err := client.GetManifest("")

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if newETag != "server-etag-1" {
		t.Errorf("expected etag 'server-etag-1', got %q", newETag)
	}
	iconsGroup, ok := got.Groups["icons"]
	if !ok {
		t.Fatalf("expected icons group to be present, got groups: %#v", got.Groups)
	}
	if len(iconsGroup.Items) != 1 {
		t.Errorf("expected 1 icon item, got %d", len(iconsGroup.Items))
	}
	if iconsGroup.Items[0].Name != "icon-1.png" {
		t.Errorf("expected name 'icon-1.png', got %q", iconsGroup.Items[0].Name)
	}
}

func TestGetManifest_304_NotModified(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == "existing-etag" {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := manifest.NewHTTPClient(srv.URL, "test-token")
	_, _, err := client.GetManifest("existing-etag")

	if !errors.Is(err, manifest.ErrNotModified) {
		t.Errorf("expected ErrNotModified, got %v", err)
	}
}

func TestGetManifest_500_ServerError(t *testing.T) {
	srv := makeTestServer(t, http.StatusInternalServerError, nil, "")
	defer srv.Close()

	client := manifest.NewHTTPClient(srv.URL, "test-token")
	_, _, err := client.GetManifest("")

	if err == nil {
		t.Fatal("expected error on 500, got nil")
	}
}

func TestGetManifest_401_Unauthorized(t *testing.T) {
	srv := makeTestServer(t, http.StatusUnauthorized, nil, "")
	defer srv.Close()

	client := manifest.NewHTTPClient(srv.URL, "bad-token")
	_, _, err := client.GetManifest("")

	if err == nil {
		t.Fatal("expected error on 401, got nil")
	}
}

func TestGetManifest_ReturnsNewETagFromHeader(t *testing.T) {
	srv := makeTestServer(t, http.StatusOK, manifest.DeviceContentManifestResponseV2{}, "brand-new-etag")
	defer srv.Close()

	client := manifest.NewHTTPClient(srv.URL, "test-token")
	_, newETag, err := client.GetManifest("old-etag")

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if newETag != "brand-new-etag" {
		t.Errorf("expected 'brand-new-etag', got %q", newETag)
	}
}
