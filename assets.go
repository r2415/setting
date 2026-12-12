package setting

import "embed"

//go:embed manifest.yaml
var DefaultManifest []byte

//go:embed all:dotfiles
var Dotfiles embed.FS
