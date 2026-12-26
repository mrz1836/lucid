package contactdaily

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestContactDailyIsModelFree is the P9 guard for the daily note (ADR-0017 §3):
// the note is a fixed template rendered from the deterministic due view, so
// friend names must never reach a model provider. It parses every non-test .go
// file here and asserts none imports a provider, an agent package, the compose
// kit, a vendor LLM SDK, or any package whose path contains "model".
//
// Like the Monday post's guard it forbids the bare substring "model" as a
// catch-all for a model package the named entries do not list. The node takes
// its clock from go-foundation/clock, so no legitimate import here contains the
// substring.
func TestContactDailyIsModelFree(t *testing.T) {
	entries, err := os.ReadDir(".")
	require.NoError(t, err)

	forbidden := []string{
		"internal/provider", "internal/agents", "internal/composekit",
		"openai", "anthropic", "ollama", "genai", "/llm", "model",
	}
	fset := token.NewFileSet()
	var scanned int
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, perr := parser.ParseFile(fset, filepath.Join(".", name), nil, parser.ImportsOnly)
		require.NoError(t, perr)
		for _, imp := range f.Imports {
			for _, bad := range forbidden {
				require.NotContainsf(t, strings.ToLower(imp.Path.Value), bad,
					"contactdaily file %s imports %s — the daily note must stay model-free", name, imp.Path.Value)
			}
		}
		scanned++
	}
	require.GreaterOrEqual(t, scanned, 2, "expected to scan the package's source files")
}
