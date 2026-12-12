package jsonc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
)

func formatJSON(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func parseObject(existing []byte) (map[string]any, bool, error) {
	cleaned := bytes.TrimSpace(Strip(existing))
	if len(cleaned) == 0 {
		return map[string]any{}, false, nil
	}
	var m map[string]any
	if err := json.Unmarshal(cleaned, &m); err != nil || m == nil {
		return map[string]any{}, true, nil
	}
	return m, false, nil
}

// MergeMissing keeps existing keys and fills any missing keys from defaults.
// When existing is invalid JSON, invalid is true and out contains only defaults.
func MergeMissing(existing []byte, defaults map[string]any) (out []byte, invalid bool, err error) {
	m, invalid, _ := parseObject(existing)
	if invalid {
		m = map[string]any{}
	}
	for k, v := range defaults {
		if _, exists := m[k]; !exists {
			m[k] = v
		}
	}
	out, err = formatJSON(m)
	return out, invalid, err
}

// MergeMCP merges servers into top-level mcpServers, preserving foreign entries and other keys.
func MergeMCP(existing []byte, servers map[string]any) (out []byte, invalid bool, err error) {
	root, invalid, _ := parseObject(existing)
	if invalid {
		root = map[string]any{}
	}
	mcpMap := map[string]any{}
	if raw, ok := root["mcpServers"]; ok {
		if existingMap, ok := raw.(map[string]any); ok {
			maps.Copy(mcpMap, existingMap)
		}
	}
	maps.Copy(mcpMap, servers)
	root["mcpServers"] = mcpMap
	out, err = formatJSON(root)
	return out, invalid, err
}

// RemoveMCP deletes ids from mcpServers while keeping other entries and top-level keys.
func RemoveMCP(existing []byte, ids []string) ([]byte, error) {
	cleaned := bytes.TrimSpace(Strip(existing))
	if len(cleaned) == 0 {
		return []byte("{}\n"), nil
	}
	var root map[string]any
	if err := json.Unmarshal(cleaned, &root); err != nil {
		return nil, fmt.Errorf("parse mcp_config.json: %w", err)
	}
	if root == nil {
		return []byte("{}\n"), nil
	}
	if raw, ok := root["mcpServers"]; ok {
		if mcpMap, ok := raw.(map[string]any); ok {
			for _, id := range ids {
				delete(mcpMap, id)
			}
			root["mcpServers"] = mcpMap
		}
	}
	return formatJSON(root)
}
