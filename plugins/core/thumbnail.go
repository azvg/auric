package core

import _ "embed"

//go:embed assets/black.jpg
var defaultThumbnailBytes []byte

func DefaultThumbnail() []byte {
	return defaultThumbnailBytes
}
