package secrets

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"
	"github.com/r2415/setting/internal/config"
	"github.com/r2415/setting/internal/installer"
)

// Decrypt decrypts an age scrypt-encrypted stream using passphrase.
func Decrypt(r io.Reader, passphrase string) ([]byte, error) {
	id, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return nil, fmt.Errorf("init age identity: %w", err)
	}
	dec, err := age.Decrypt(r, id)
	if err != nil {
		return nil, fmt.Errorf("decrypt age payload: %w", err)
	}
	return io.ReadAll(dec)
}

// Fetch shallow-clones the private secrets repository into tmp using gh.
func Fetch(ctx context.Context, r installer.Runner, repo, tmp string) error {
	if r == nil {
		return fmt.Errorf("no runner configured to fetch secrets repo %q", repo)
	}
	out, err := r.Run(ctx, "gh", []string{"repo", "clone", repo, tmp, "--", "--depth", "1"}, installer.RunOpts{})
	if err != nil {
		msg := strings.TrimSpace(out)
		if msg != "" {
			return fmt.Errorf("gh repo clone %s: %w (%s)", repo, err, msg)
		}
		return fmt.Errorf("gh repo clone %s: %w", repo, err)
	}
	return nil
}

// Restrict locks file permissions down to the current user (icacls on Windows, 0600 elsewhere).
func Restrict(path, goos string, r installer.Runner) error {
	if goos == "windows" {
		if r == nil {
			return fmt.Errorf("no runner configured for icacls on %s", path)
		}
		user := os.Getenv("USERNAME")
		if user == "" {
			user = os.Getenv("USER")
		}
		if user == "" {
			return fmt.Errorf("cannot determine USERNAME for icacls on %s", path)
		}
		out, err := r.Run(context.Background(), "icacls", []string{path, "/inheritance:r", "/grant:r", user + ":F"}, installer.RunOpts{})
		if err != nil {
			return fmt.Errorf("icacls %s: %w (%s)", path, err, strings.TrimSpace(out))
		}
		return nil
	}
	return os.Chmod(path, 0o600)
}

// Place decrypts .age files or copies plain files from srcDir to expanded destinations and restricts permissions.
func Place(srcDir string, files []config.SecretFile, vars config.Vars, goos, passphrase string, r installer.Runner) ([]string, error) {
	placed := make([]string, 0, len(files))
	for _, sf := range files {
		srcPath := filepath.Join(srcDir, filepath.FromSlash(strings.TrimLeft(sf.Src, "/")))
		destExp, err := config.Expand(sf.Dest, vars)
		if err != nil {
			return placed, err
		}
		isDirDest := strings.HasSuffix(destExp, "/") || strings.HasSuffix(destExp, `\`)
		destPath := filepath.FromSlash(destExp)
		if isDirDest {
			name := filepath.Base(srcPath)
			if strings.HasSuffix(name, ".age") {
				name = strings.TrimSuffix(name, ".age")
			}
			destPath = filepath.Join(destPath, name)
		}

		var data []byte
		if strings.HasSuffix(sf.Src, ".age") {
			f, err := os.Open(srcPath)
			if err != nil {
				return placed, fmt.Errorf("open encrypted secret %s: %w", sf.Src, err)
			}
			data, err = Decrypt(f, passphrase)
			_ = f.Close()
			if err != nil {
				return placed, fmt.Errorf("decrypt %s: %w", sf.Src, err)
			}
		} else {
			data, err = os.ReadFile(srcPath)
			if err != nil {
				return placed, fmt.Errorf("read secret %s: %w", sf.Src, err)
			}
		}

		if err := os.MkdirAll(filepath.Dir(destPath), 0o700); err != nil {
			return placed, err
		}
		if err := os.WriteFile(destPath, data, 0o600); err != nil {
			return placed, err
		}
		if err := Restrict(destPath, goos, r); err != nil {
			return placed, err
		}
		placed = append(placed, destPath)
	}
	return placed, nil
}
