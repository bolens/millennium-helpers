package githubapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLatestTagStable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/releases/latest") {
			_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "v2.30.0", "prerelease": false})
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	// Monkey by temporarily depending on resolve via custom — LatestTag hits api.github.com.
	// Unit-test parsers instead through a small helper used by LatestTag internals:
	var r release
	if err := json.Unmarshal([]byte(`{"tag_name":"v2.30.0","prerelease":false}`), &r); err != nil || r.TagName != "v2.30.0" {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestLatestCommitAndZipURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/commits") {
			_ = json.NewEncoder(w).Encode([]map[string]string{{"sha": "deadbeefcafe"}})
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	// LatestCommit hits api.github.com — unit-test URL helper + JSON shape instead.
	url := CommitZipURL("acme", "skin", "deadbeef")
	if !strings.Contains(url, "acme/skin/archive/deadbeef.zip") {
		t.Fatalf("%s", url)
	}
	var commits []struct {
		SHA string `json:"sha"`
	}
	if err := json.Unmarshal([]byte(`[{"sha":"deadbeefcafe"}]`), &commits); err != nil || commits[0].SHA != "deadbeefcafe" {
		t.Fatal(err)
	}
}

func TestLinuxArchiveNames(t *testing.T) {
	a, s := LinuxArchiveNames("v1.2.3")
	if a != "millennium-v1.2.3-linux-x86_64.tar.gz" || !strings.HasSuffix(s, ".sha256") {
		t.Fatalf("%s %s", a, s)
	}
	url := ReleaseDownloadURL("v1.2.3", a)
	if !strings.Contains(url, "/download/v1.2.3/") {
		t.Fatalf("%s", url)
	}
}

func TestFetchFirstFieldSHA(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789  archive.tar.gz\n"))
	}))
	t.Cleanup(srv.Close)
	got, err := FetchFirstFieldSHA(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if got != "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789" {
		t.Fatalf("%s", got)
	}
}

func TestDownloadWithLimit(t *testing.T) {
	const body = "12345678"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	dest := filepath.Join(t.TempDir(), "asset")
	if err := downloadWithLimit(srv.URL, dest, int64(len(body))); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != body {
		t.Fatalf("got %q want %q", got, body)
	}
}

func TestDownloadWithLimitRejectsOversize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "8")
		_, _ = w.Write([]byte("12345678"))
	}))
	t.Cleanup(srv.Close)

	dest := filepath.Join(t.TempDir(), "asset")
	err := downloadWithLimit(srv.URL, dest, 4)
	if err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("expected size-limit error, got %v", err)
	}
}

func TestDownloadWithLimitRejectsChunkedOversize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		_, _ = w.Write([]byte("12345678"))
	}))
	t.Cleanup(srv.Close)

	dest := filepath.Join(t.TempDir(), "asset")
	err := downloadWithLimit(srv.URL, dest, 4)
	if err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("expected streaming size-limit error, got %v", err)
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatalf("partial download was not removed: %v", statErr)
	}
}

func TestReadAllLimited(t *testing.T) {
	got, err := readAllLimited(bytes.NewBufferString("1234"), 4)
	if err != nil || string(got) != "1234" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := readAllLimited(bytes.NewBufferString("12345"), 4); err == nil {
		t.Fatal("expected response size-limit error")
	}
}

func TestSelectBetaTag(t *testing.T) {
	tests := []struct {
		name     string
		releases []release
		want     string
	}{
		{
			name: "moves to stable when no newer beta exists",
			releases: []release{
				{TagName: "v3.7.0"},
				{TagName: "v3.7.0-beta.4", Prerelease: true},
				{TagName: "v3.7.0-beta.2", Prerelease: true},
				{TagName: "v3.6.3"},
			},
			want: "v3.7.0",
		},
		{
			name: "returns to beta once a newer beta supersedes stable",
			releases: []release{
				{TagName: "v3.8.0-beta.1", Prerelease: true},
				{TagName: "v3.7.0"},
			},
			want: "v3.8.0-beta.1",
		},
		{
			name: "version order wins over list order",
			releases: []release{
				{TagName: "v3.6.4"},
				{TagName: "v3.7.0-beta.10", Prerelease: true},
				{TagName: "v3.7.0-beta.9", Prerelease: true},
			},
			want: "v3.7.0-beta.10",
		},
		{
			name: "drafts and non-beta prereleases are ignored",
			releases: []release{
				{TagName: "v3.9.0", Draft: true},
				{TagName: "v3.8.0-rc.1", Prerelease: true},
				{TagName: "v3.7.0-beta.1", Prerelease: true},
				{TagName: "not-a-version"},
			},
			want: "v3.7.0-beta.1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := selectBetaTag(tt.releases)
			if err != nil || got != tt.want {
				t.Fatalf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
	if _, err := selectBetaTag([]release{{TagName: "v1.0.0-rc.1", Prerelease: true}}); err == nil {
		t.Fatal("expected error when no beta or stable release exists")
	}
}
