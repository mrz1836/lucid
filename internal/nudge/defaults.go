package nudge

import "embed"

// defaultFiles holds the generic, OSS-safe default templates shipped in the
// binary — one per [Kind], used whenever the configured template path is empty.
//
//go:embed defaults/*.md
var defaultFiles embed.FS

// Default returns the embedded generic default template for kind, or nil for an
// unknown kind. The bytes are a fresh copy, so a caller may not alter the
// shipped default.
func Default(kind Kind) []byte {
	spec, ok := kindSpecs[kind]
	if !ok {
		return nil
	}
	b, err := defaultFiles.ReadFile("defaults/" + spec.defaultFile)
	if err != nil {
		return nil
	}
	return b
}
