package nudge

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestNudgeIsModelFree is the P9 guard for the template seam (ADR-0017 §1): the
// follow-up and weigh-in render deterministically from a fixed template, so
// nothing here may reach a model or the network. It parses every non-test .go
// file and asserts none imports a provider, an agent package, the compose kit,
// a vendor LLM SDK, any package whose path contains "model", or net/http.
func TestNudgeIsModelFree(t *testing.T) {
	entries, err := os.ReadDir(".")
	require.NoError(t, err)

	forbidden := []string{
		"internal/provider", "internal/agents", "internal/composekit",
		"openai", "anthropic", "ollama", "genai", "/llm", "model", "net/http",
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
					"nudge file %s imports %s — the template seam must stay model-free", name, imp.Path.Value)
			}
		}
		scanned++
	}
	require.GreaterOrEqual(t, scanned, 4, "expected to scan the package's source files")
}
