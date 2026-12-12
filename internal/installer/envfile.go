package installer

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
)

func psSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func shSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// RenderEnvPS1 renders a PowerShell script with UTF-8 BOM prepending dirs to PATH and setting vars.
func RenderEnvPS1(dirs []string, vars map[string]string) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})

	if len(dirs) > 0 {
		joined := strings.Join(dirs, ";") + ";"
		fmt.Fprintf(&buf, "$env:Path = %s + $env:Path\r\n", psSingleQuote(joined))
	}

	keys := make([]string, 0, len(vars))
	for k := range vars {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&buf, "$env:%s = %s\r\n", k, psSingleQuote(vars[k]))
	}
	return buf.Bytes()
}

// RenderEnvSh renders a POSIX shell script prepending dirs to PATH and exporting vars.
func RenderEnvSh(dirs []string, vars map[string]string) []byte {
	var buf bytes.Buffer
	if len(dirs) > 0 {
		joined := strings.Join(dirs, ":")
		fmt.Fprintf(&buf, "export PATH=%s:\"$PATH\"\n", shSingleQuote(joined))
	}

	keys := make([]string, 0, len(vars))
	for k := range vars {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&buf, "export %s=%s\n", k, shSingleQuote(vars[k]))
	}
	return buf.Bytes()
}
