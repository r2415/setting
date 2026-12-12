package installer

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/r2415/setting/internal/config"
)

func makeZipBytes(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeTarGzBytes(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	for name, body := range entries {
		hdr := &tar.Header{
			Name: name,
			Mode: 0o755,
			Size: int64(len(body)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func shaHex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestEnsureArchiveCacheHit(t *testing.T) {
	payload := makeZipBytes(t, map[string]string{"bin/tool.exe": "ok"})
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	tmpDir := t.TempDir()
	art := config.Artifact{Type: "zip", URL: srv.URL + "/tool.zip", SHA256: shaHex(payload)}
	f := HTTPFetcher{Version: "test"}

	p1, err := EnsureArchive(context.Background(), f, art, "mytool", "1.0.0", "windows", cacheDir, tmpDir)
	if err != nil {
		t.Fatalf("first EnsureArchive failed: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits = %d, want 1", hits.Load())
	}

	p2, err := EnsureArchive(context.Background(), f, art, "mytool", "1.0.0", "windows", cacheDir, tmpDir)
	if err != nil {
		t.Fatalf("second EnsureArchive failed: %v", err)
	}
	if p1 != p2 {
		t.Errorf("paths differ: %q vs %q", p1, p2)
	}
	if hits.Load() != 1 {
		t.Fatalf("second call should reuse cache; hits = %d, want 1", hits.Load())
	}
}

func TestEnsureArchiveSHAMismatchCleansUp(t *testing.T) {
	payload := []byte("corrupt zip payload")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	tmpDir := t.TempDir()
	art := config.Artifact{
		Type:   "zip",
		URL:    srv.URL + "/bad.zip",
		SHA256: "0000000000000000000000000000000000000000000000000000000000000000",
	}
	_, err := EnsureArchive(context.Background(), HTTPFetcher{Version: "test"}, art, "badtool", "1.0.0", "windows", cacheDir, tmpDir)
	if err == nil {
		t.Fatal("expected sha mismatch error")
	}

	archivesDir := filepath.Join(cacheDir, "archives")
	entries, _ := os.ReadDir(archivesDir)
	if len(entries) != 0 {
		t.Fatalf("expected no leftover files in cache archives dir, got %v", entries)
	}
}

func TestFetchPartialNotLeft(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		_, _ = w.Write([]byte("partial"))
	}))
	defer srv.Close()

	dir := t.TempDir()
	dst := filepath.Join(dir, "file.zip")
	err := (HTTPFetcher{Version: "test"}).Fetch(context.Background(), srv.URL, dst)
	if err == nil {
		t.Fatal("expected error for truncated HTTP response")
	}
	if _, statErr := os.Stat(dst); !os.IsNotExist(statErr) {
		t.Errorf("final file %s should not exist", dst)
	}
	if _, statErr := os.Stat(dst + ".part"); !os.IsNotExist(statErr) {
		t.Errorf("part file %s.part should be cleaned up", dst)
	}
}

func TestExtractZipSlipRejected(t *testing.T) {
	payload := makeZipBytes(t, map[string]string{"../../evil.txt": "pwn"})
	archive := filepath.Join(t.TempDir(), "slip.zip")
	if err := os.WriteFile(archive, payload, 0o644); err != nil {
		t.Fatal(err)
	}

	parent := t.TempDir()
	dest := filepath.Join(parent, "sub", "tool")
	if err := Extract(archive, "zip", dest); err == nil {
		t.Fatal("expected zip-slip error")
	}
	if _, err := os.Stat(filepath.Join(parent, "evil.txt")); !os.IsNotExist(err) {
		t.Fatalf("zip-slip escaped outside dest")
	}
}

func TestExtractTarGz(t *testing.T) {
	payload := makeTarGzBytes(t, map[string]string{
		"pkg/bin/hello": "hi",
		"pkg/README.md": "doc",
	})
	archive := filepath.Join(t.TempDir(), "pkg.tar.gz")
	if err := os.WriteFile(archive, payload, 0o644); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(t.TempDir(), "out")
	if err := Extract(archive, "tar.gz", dest); err != nil {
		t.Fatalf("Extract tar.gz failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dest, "pkg", "bin", "hello"))
	if err != nil || string(got) != "hi" {
		t.Fatalf("got %q, err=%v", got, err)
	}
}

func TestInstallToolIdempotent(t *testing.T) {
	payload := makeZipBytes(t, map[string]string{"tool.exe": "v1"})
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	tmpDir := t.TempDir()
	dest := filepath.Join(t.TempDir(), "tools", "mytool")
	art := config.Artifact{Type: "zip", URL: srv.URL + "/t.zip", SHA256: shaHex(payload)}
	env := &Env{Fetcher: HTTPFetcher{Version: "test"}, GOOS: "windows"}

	if err := InstallTool(context.Background(), env, art, "mytool", "1.0.0", cacheDir, tmpDir, dest); err != nil {
		t.Fatalf("first InstallTool failed: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits = %d, want 1", hits.Load())
	}

	// Second install with same version should skip even download/extract
	if err := InstallTool(context.Background(), env, art, "mytool", "1.0.0", cacheDir, tmpDir, dest); err != nil {
		t.Fatalf("second InstallTool failed: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected second InstallTool to skip, hits = %d", hits.Load())
	}
	verBytes, err := os.ReadFile(filepath.Join(dest, ".labkit-version"))
	if err != nil || string(verBytes) != "1.0.0" {
		t.Fatalf(".labkit-version = %q, err=%v", verBytes, err)
	}
}

func makeTarGzWithSymlink(t *testing.T, linkName, linkTarget string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	body := []byte("cli-js")
	if err := tw.WriteHeader(&tar.Header{Name: "pkg/lib/cli.js", Mode: 0o755, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.WriteHeader(&tar.Header{Name: linkName, Typeflag: tar.TypeSymlink, Linkname: linkTarget, Mode: 0o777}); err != nil {
		t.Fatal(err)
	}
	_ = tw.Close()
	_ = gw.Close()
	return buf.Bytes()
}

func TestExtractTarGzSymlinkEscapeRejected(t *testing.T) {
	payload := makeTarGzWithSymlink(t, "pkg/bin/evil", "../../../outside")
	archive := filepath.Join(t.TempDir(), "evil-sym.tar.gz")
	if err := os.WriteFile(archive, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "out")
	if err := Extract(archive, "tar.gz", dest); err == nil {
		t.Fatal("expected symlink escape error")
	}
}

func TestExtractTarGzRelativeSymlinkAccepted(t *testing.T) {
	payload := makeTarGzWithSymlink(t, "pkg/bin/npm", "../lib/cli.js")
	archive := filepath.Join(t.TempDir(), "good-sym.tar.gz")
	if err := os.WriteFile(archive, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "out")
	if err := Extract(archive, "tar.gz", dest); err != nil {
		t.Fatalf("Extract valid relative symlink failed: %v", err)
	}
}
