package jsonc

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestStripCommentsKeepsURLsInStrings(t *testing.T) {
	in := []byte(`{
  // line comment with "http://ignore.me"
  "url": "https://example.com/a//b/*c*/", /* block
  comment */
  "ok": true
}`)
	got := Strip(in)
	var m map[string]any
	if err := json.Unmarshal(got, &m); err != nil {
		t.Fatalf("unmarshal stripped failed: %v\nstripped:\n%s", err, got)
	}
	if m["url"] != "https://example.com/a//b/*c*/" {
		t.Fatalf("url = %v", m["url"])
	}
}

func TestStripTrailingComma(t *testing.T) {
	in := []byte(`{
  "arr": [1, 2, /* comment */],
  "obj": {"a": 1,},
}`)
	got := Strip(in)
	var m map[string]any
	if err := json.Unmarshal(got, &m); err != nil {
		t.Fatalf("unmarshal stripped failed: %v\nstripped:\n%s", err, got)
	}
}

func TestMergeMissingPreservesUserValue(t *testing.T) {
	existing := []byte(`// user settings
{
  "editor.tabSize": 4,
  "custom.flag": true,
}`)
	defaults := map[string]any{
		"editor.tabSize":      2,
		"editor.formatOnSave": true,
	}
	out, invalid, err := MergeMissing(existing, defaults)
	if err != nil || invalid {
		t.Fatalf("MergeMissing invalid=%v err=%v", invalid, err)
	}
	if !bytes.HasSuffix(out, []byte("\n")) {
		t.Errorf("output missing trailing newline")
	}
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got["editor.tabSize"] != float64(4) {
		t.Errorf("editor.tabSize = %v, want 4", got["editor.tabSize"])
	}
	if got["editor.formatOnSave"] != true {
		t.Errorf("editor.formatOnSave = %v, want true", got["editor.formatOnSave"])
	}
	if got["custom.flag"] != true {
		t.Errorf("custom.flag = %v, want true", got["custom.flag"])
	}
}

func TestMergeMissingEmptyFile(t *testing.T) {
	defaults := map[string]any{"files.autoSave": "afterDelay"}
	for _, in := range [][]byte{nil, {}, []byte("   \r\n\t  ")} {
		out, invalid, err := MergeMissing(in, defaults)
		if err != nil || invalid {
			t.Fatalf("MergeMissing(%q) invalid=%v err=%v", in, invalid, err)
		}
		var got map[string]any
		if err := json.Unmarshal(out, &got); err != nil {
			t.Fatal(err)
		}
		if got["files.autoSave"] != "afterDelay" {
			t.Errorf("files.autoSave = %v", got["files.autoSave"])
		}
	}
}

func TestMergeMissingInvalid(t *testing.T) {
	defaults := map[string]any{"files.autoSave": "afterDelay"}
	out, invalid, err := MergeMissing([]byte("{not valid json"), defaults)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !invalid {
		t.Fatal("expected invalid=true")
	}
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got["files.autoSave"] != "afterDelay" {
		t.Errorf("got = %v", got)
	}
}

func TestMergeMCPZeroByte(t *testing.T) {
	servers := map[string]any{
		"context7": map[string]any{"url": "https://mcp.context7.com/mcp"},
	}
	out, invalid, err := MergeMCP([]byte{}, servers)
	if err != nil || invalid {
		t.Fatalf("MergeMCP invalid=%v err=%v", invalid, err)
	}
	var got struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got.MCPServers["context7"]["url"] != "https://mcp.context7.com/mcp" {
		t.Fatalf("got = %+v", got)
	}
}

func TestMergeMCPPreservesForeign(t *testing.T) {
	existing := []byte(`{
  "otherKey": "keep",
  "mcpServers": {
    "foreign": {"command": "foo"}
  }
}`)
	servers := map[string]any{
		"context7": map[string]any{"url": "https://mcp.context7.com/mcp"},
	}
	out, invalid, err := MergeMCP(existing, servers)
	if err != nil || invalid {
		t.Fatalf("MergeMCP invalid=%v err=%v", invalid, err)
	}
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got["otherKey"] != "keep" {
		t.Errorf("lost top-level key otherKey: %v", got)
	}
	srv := got["mcpServers"].(map[string]any)
	if _, ok := srv["foreign"]; !ok {
		t.Errorf("lost foreign server: %v", srv)
	}
	if _, ok := srv["context7"]; !ok {
		t.Errorf("missing context7 server: %v", srv)
	}
}

func TestMergeMCPReplacesOwn(t *testing.T) {
	existing := []byte(`{"mcpServers": {"github": {"command": "old"}, "foreign": {"url": "https://x"}}}`)
	servers := map[string]any{
		"github": map[string]any{"command": "new"},
	}
	out, invalid, err := MergeMCP(existing, servers)
	if err != nil || invalid {
		t.Fatalf("MergeMCP invalid=%v err=%v", invalid, err)
	}
	var got struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got.MCPServers["github"]["command"] != "new" {
		t.Errorf("github = %v, want new", got.MCPServers["github"])
	}
	if got.MCPServers["foreign"]["url"] != "https://x" {
		t.Errorf("foreign lost")
	}
}

func TestRemoveMCP(t *testing.T) {
	existing := []byte(`{"mcpServers": {"github": {"command": "x"}, "context7": {"url": "y"}, "foreign": {"url": "z"}}}`)
	out, err := RemoveMCP(existing, []string{"github", "context7"})
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got.MCPServers["github"]; ok {
		t.Errorf("github should be removed")
	}
	if _, ok := got.MCPServers["context7"]; ok {
		t.Errorf("context7 should be removed")
	}
	if got.MCPServers["foreign"]["url"] != "z" {
		t.Errorf("foreign should remain")
	}
}
