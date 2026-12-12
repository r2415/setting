package config

import (
	"fmt"
	"os"
	"strings"
)

// Load parses a Manifest from an embedded byte slice (when src is empty),
// an HTTP(S) URL via fetch, or a local file path.
func Load(src string, embedded []byte, fetch func(url string) ([]byte, error)) (*Manifest, error) {
	var data []byte
	var err error

	switch {
	case src == "":
		data = embedded
	case strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://"):
		if fetch == nil {
			return nil, fmt.Errorf("cannot fetch %q: no fetcher configured", src)
		}
		data, err = fetch(src)
		if err != nil {
			return nil, fmt.Errorf("fetch manifest %q: %w", src, err)
		}
	default:
		data, err = os.ReadFile(src)
		if err != nil {
			return nil, fmt.Errorf("read manifest %q: %w", src, err)
		}
	}

	return Parse(data)
}
