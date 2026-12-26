package workout

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestFollowupIsModelFree is the P9 guard for the afternoon follow-up (ADR-0017
// §2): the follow-up renders a fixed template deterministically, so its source
// may reach no model, agent or network. It parses followup.go and asserts no
// import names a provider, an agent package, the compose kit, a vendor LLM SDK,
// any package whose path contains "model", or net/http — the same forbidden
// list the template seam (internal/nudge) is held to. The daily card's files
// may phrase through a provider; this file never does.
func TestFollowupIsModelFree(t *testing.T) {
	forbidden := []string{
		"internal/provider", "internal/agents", "internal/composekit",
		"openai", "anthropic", "ollama", "genai", "/llm", "model", "net/http",
	}
	f, err := parser.ParseFile(token.NewFileSet(), "followup.go", nil, parser.ImportsOnly)
	require.NoError(t, err)
	require.NotEmpty(t, f.Imports, "expected to scan followup.go's imports")
	for _, imp := range f.Imports {
		for _, bad := range forbidden {
			require.NotContainsf(t, strings.ToLower(imp.Path.Value), bad,
				"followup.go imports %s — the follow-up must stay model-free", imp.Path.Value)
		}
	}
}
