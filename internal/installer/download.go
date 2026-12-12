package installer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/r2415/setting/internal/config"
)

// HTTPFetcher downloads files over HTTP(S) into <dst>.part before atomically renaming.
type HTTPFetcher struct {
	Version string
	Client  *http.Client
}

// Fetch downloads url to dst via a temporary .part file.
func (f HTTPFetcher) Fetch(ctx context.Context, url, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("create download dir: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	ver := f.Version
	if ver == "" {
		ver = "dev"
	}
	req.Header.Set("User-Agent", "labkit/"+ver)

	client := f.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("fetch %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("fetch %s: HTTP %d", url, resp.StatusCode)
	}

	part := dst + ".part"
	out, err := os.Create(part)
	if err != nil {
		return fmt.Errorf("create part file: %w", err)
	}

	cleanup := func() {
		_ = out.Close()
		_ = os.Remove(part)
	}

	written, err := io.Copy(out, resp.Body)
	if err != nil {
		cleanup()
		return fmt.Errorf("download %s: %w", url, err)
	}
	if resp.ContentLength >= 0 && written != resp.ContentLength {
		cleanup()
		return fmt.Errorf("download %s: truncated (%d of %d bytes)", url, written, resp.ContentLength)
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(part)
		return fmt.Errorf("close part file: %w", err)
	}
	if err := os.Rename(part, dst); err != nil {
		_ = os.Remove(part)
		return fmt.Errorf("finalize download: %w", err)
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// EnsureArchive returns a verified local archive path for the tool artifact, reusing cacheDir when valid.
func EnsureArchive(ctx context.Context, f Fetcher, a config.Artifact, toolID, version, goos, cacheDir, tmpDir string) (string, error) {
	ext := a.Type
	if ext == "" {
		ext = "zip"
	}
	name := fmt.Sprintf("%s-%s-%s.%s", toolID, version, goos, ext)

	var dst string
	if cacheDir != "" {
		dst = filepath.Join(cacheDir, "archives", name)
		if a.SHA256 != "skip" {
			if actual, err := fileSHA256(dst); err == nil && strings.EqualFold(actual, a.SHA256) {
				return dst, nil
			}
			_ = os.Remove(dst)
		}
	} else {
		if tmpDir == "" {
			tmpDir = os.TempDir()
		}
		dst = filepath.Join(tmpDir, name)
	}

	if f == nil {
		return "", fmt.Errorf("no fetcher configured for %s", toolID)
	}
	if err := f.Fetch(ctx, a.URL, dst); err != nil {
		return "", err
	}

	if a.SHA256 != "skip" {
		actual, err := fileSHA256(dst)
		if err != nil {
			_ = os.Remove(dst)
			return "", fmt.Errorf("hash %s: %w", dst, err)
		}
		if !strings.EqualFold(actual, a.SHA256) {
			_ = os.Remove(dst)
			return "", fmt.Errorf("sha256 mismatch for %s: got %s, want %s", toolID, actual, a.SHA256)
		}
	}
	return dst, nil
}

// InstallTool ensures the archive is fetched and extracted into dest unless .labkit-version already matches.
func InstallTool(ctx context.Context, env *Env, a config.Artifact, toolID, version, cacheDir, tmpDir, dest string) error {
	verFile := filepath.Join(dest, ".labkit-version")
	if version != "latest" {
		if b, err := os.ReadFile(verFile); err == nil && strings.TrimSpace(string(b)) == version {
			return nil
		}
	}

	var f Fetcher
	if env != nil {
		f = env.Fetcher
	}
	goos := ""
	if env != nil {
		goos = env.GOOS
	}

	archive, err := EnsureArchive(ctx, f, a, toolID, version, goos, cacheDir, tmpDir)
	if err != nil {
		return err
	}
	if cacheDir == "" {
		defer os.Remove(archive)
	}

	if err := os.RemoveAll(dest); err != nil {
		return fmt.Errorf("clean %s: %w", dest, err)
	}
	if err := Extract(archive, a.Type, dest); err != nil {
		_ = os.RemoveAll(dest)
		return fmt.Errorf("extract %s: %w", toolID, err)
	}
	if err := os.WriteFile(verFile, []byte(version), 0o644); err != nil {
		return fmt.Errorf("write version marker: %w", err)
	}
	return nil
}
