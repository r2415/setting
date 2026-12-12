package secrets

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"filippo.io/age"
	"github.com/r2415/setting/internal/config"
	"github.com/r2415/setting/internal/installer"
)

func encryptAge(t *testing.T, plaintext, passphrase string) []byte {
	t.Helper()
	rec, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w, err := age.Encrypt(&buf, rec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, plaintext); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type stubRunner struct {
	calls [][]string
}

func (s *stubRunner) Run(_ context.Context, name string, args []string, _ installer.RunOpts) (string, error) {
	s.calls = append(s.calls, append([]string{name}, args...))
	return "", nil
}

func TestDecryptRoundTrip(t *testing.T) {
	ct := encryptAge(t, "API_KEY=supersecret\n", "correct-horse-battery-staple")
	pt, err := Decrypt(bytes.NewReader(ct), "correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	if string(pt) != "API_KEY=supersecret\n" {
		t.Fatalf("plaintext = %q", pt)
	}
}

func TestDecryptWrongPassphrase(t *testing.T) {
	ct := encryptAge(t, "secret", "right-pass")
	if _, err := Decrypt(bytes.NewReader(ct), "wrong-pass"); err == nil {
		t.Fatal("expected error for wrong passphrase")
	}
}

func TestPlaceCopiesPlainAndDecryptsAge(t *testing.T) {
	srcDir := t.TempDir()
	dstBase := t.TempDir()
	t.Setenv("USERNAME", "alice")

	enc := encryptAge(t, "TOKEN=abc\n", "my-pass")
	if err := os.WriteFile(filepath.Join(srcDir, ".env.age"), enc, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "id_ed25519.pub"), []byte("ssh-ed25519 AAAA"), 0o644); err != nil {
		t.Fatal(err)
	}

	files := []config.SecretFile{
		{Src: ".env.age", Dest: "{WORKSPACE}/.env"},
		{Src: "id_ed25519.pub", Dest: "{HOME}/.ssh/"},
	}
	vars := config.Vars{
		"WORKSPACE": filepath.ToSlash(filepath.Join(dstBase, "work")),
		"HOME":      filepath.ToSlash(dstBase),
	}

	sr := &stubRunner{}
	placed, err := Place(srcDir, files, vars, "windows", "my-pass", sr)
	if err != nil {
		t.Fatalf("Place failed: %v", err)
	}
	wantEnv := filepath.Join(dstBase, "work", ".env")
	wantPub := filepath.Join(dstBase, ".ssh", "id_ed25519.pub")
	if !reflect.DeepEqual(placed, []string{wantEnv, wantPub}) {
		t.Fatalf("placed = %v, want [%s %s]", placed, wantEnv, wantPub)
	}
	if b, err := os.ReadFile(wantEnv); err != nil || string(b) != "TOKEN=abc\n" {
		t.Fatalf(".env = %q, err=%v", b, err)
	}
	if b, err := os.ReadFile(wantPub); err != nil || string(b) != "ssh-ed25519 AAAA" {
		t.Fatalf("pub = %q, err=%v", b, err)
	}
}

func TestRestrictWindowsCommand(t *testing.T) {
	t.Setenv("USERNAME", "labuser")
	sr := &stubRunner{}
	p := `C:\Users\labuser\.ssh\id_ed25519`
	if err := Restrict(p, "windows", sr); err != nil {
		t.Fatalf("Restrict failed: %v", err)
	}
	if len(sr.calls) != 1 {
		t.Fatalf("calls = %v", sr.calls)
	}
	got := strings.Join(sr.calls[0], " ")
	want := `icacls C:\Users\labuser\.ssh\id_ed25519 /inheritance:r /grant:r labuser:F`
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
