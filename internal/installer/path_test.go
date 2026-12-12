package installer

import (
	"bytes"
	"strings"
	"testing"
)

func TestUpdatePathPrependBeforeWindowsApps(t *testing.T) {
	in := `C:\Windows\system32;C:\Users\u\AppData\Local\Microsoft\WindowsApps;C:\Users\u\AppData\Local\labkit\tools\uv\`
	got, changed := UpdatePathString(in, `C:\Users\u\AppData\Local\labkit\tools\uv`, true, ";")
	if !changed {
		t.Fatal("expected changed=true")
	}
	want := `C:\Windows\system32;C:\Users\u\AppData\Local\labkit\tools\uv;C:\Users\u\AppData\Local\Microsoft\WindowsApps`
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}

	// Inserting a brand-new entry with prepend=true puts it at index 0
	got2, changed2 := UpdatePathString(in, `C:\tools\gh\bin`, true, ";")
	if !changed2 || !strings.HasPrefix(got2, `C:\tools\gh\bin;`) {
		t.Fatalf("expected new entry prepended, got %q changed=%v", got2, changed2)
	}
}

func TestUpdatePathNoChange(t *testing.T) {
	in := `C:\Tools;C:\Other`
	got, changed := UpdatePathString(in, `c:\tools\`, true, ";")
	if changed || got != "" {
		t.Fatalf("expected no change, got %q changed=%v", got, changed)
	}
}

func TestUpdatePathDriveRoot(t *testing.T) {
	got, changed := UpdatePathString(`C:\Windows`, `C:\`, true, ";")
	if !changed || got != `C:\;C:\Windows` {
		t.Fatalf("got %q changed=%v", got, changed)
	}
}

func TestRemovePathUnder(t *testing.T) {
	in := `C:\Windows;C:\Users\교육생-PC10\AppData\Local\labkit\tools\gh\bin;C:\Users\교육생-PC10\AppData\Local\labkit\bin;C:\Other`
	got := RemovePathUnder(in, `C:\Users\교육생-PC10\AppData\Local\labkit`, ";")
	want := `C:\Windows;C:\Other`
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRenderEnvPS1HasBOMAndKorean(t *testing.T) {
	dirs := []string{
		`C:\Users\교육생-PC10\AppData\Local\labkit\tools\uv`,
		`C:\Users\교육생-PC10\work\.venv\Scripts`,
	}
	vars := map[string]string{
		"UV_CACHE_DIR": `C:\Temp\labkit cache\uv`,
	}
	got := RenderEnvPS1(dirs, vars)
	bom := []byte{0xEF, 0xBB, 0xBF}
	if !bytes.HasPrefix(got, bom) {
		t.Fatalf("env.ps1 missing UTF-8 BOM")
	}
	s := string(got[3:])
	if !strings.Contains(s, `C:\Users\교육생-PC10\AppData\Local\labkit\tools\uv`) {
		t.Errorf("missing Korean path in env.ps1: %s", s)
	}
	if !strings.Contains(s, `$env:UV_CACHE_DIR = 'C:\Temp\labkit cache\uv'`) {
		t.Errorf("missing UV_CACHE_DIR in env.ps1: %s", s)
	}
	if !strings.Contains(s, `$env:Path = '`) {
		t.Errorf("missing Path assignment in env.ps1: %s", s)
	}
}

func TestRenderEnvSh(t *testing.T) {
	dirs := []string{"/home/u/.local/share/labkit/tools/uv", "/home/u/work/.venv/bin"}
	vars := map[string]string{"UV_CACHE_DIR": "/tmp/cache/uv"}
	s := string(RenderEnvSh(dirs, vars))
	if !strings.Contains(s, `export PATH='/home/u/.local/share/labkit/tools/uv:/home/u/work/.venv/bin':"$PATH"`) {
		t.Errorf("unexpected PATH line: %s", s)
	}
	if !strings.Contains(s, `export UV_CACHE_DIR='/tmp/cache/uv'`) {
		t.Errorf("unexpected UV_CACHE_DIR line: %s", s)
	}
}

func TestUpdatePathWithExpandMatchesPercentVar(t *testing.T) {
	expand := func(s string) string {
		return strings.ReplaceAll(s, "%LOCALAPPDATA%", `C:\Users\교육생-PC10\AppData\Local`)
	}
	in := `%LOCALAPPDATA%\agy\bin;C:\Windows\system32`
	got, changed := updatePathStringWithExpand(in, `C:\Users\교육생-PC10\AppData\Local\agy\bin`, true, ";", expand)
	if changed || got != "" {
		t.Fatalf("expected no duplicate when %%LOCALAPPDATA%% expands to target; got %q changed=%v", got, changed)
	}

	inAfter := `C:\Windows\system32;C:\Users\u\AppData\Local\Microsoft\WindowsApps;%LOCALAPPDATA%\agy\bin`
	got2, changed2 := updatePathStringWithExpand(inAfter, `C:\Users\교육생-PC10\AppData\Local\agy\bin`, true, ";", expand)
	want2 := `C:\Windows\system32;%LOCALAPPDATA%\agy\bin;C:\Users\u\AppData\Local\Microsoft\WindowsApps`
	if !changed2 || got2 != want2 {
		t.Fatalf("got %q changed=%v, want %q", got2, changed2, want2)
	}
}
