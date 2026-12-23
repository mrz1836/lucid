package flynode

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"testing"
	"time"

	flywheel "github.com/mrz1836/go-flywheel"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// periodicHelperFile is the one production file allowed to build a flywheel
// periodic definition: the shared helper itself.
const periodicHelperFile = "internal/flynode/periodic.go"

// TestDeclarePeriodic_WritesTheSharedPolicyAndTheActiveFlag: every declaration
// carries the latest-only catch-up, and Active is written both ways, on a first
// insert as on a later toggle.
func TestDeclarePeriodic_WritesTheSharedPolicyAndTheActiveFlag(t *testing.T) {
	t.Parallel()
	const slug = "seam-periodic"
	now := reconcileNow()
	db, _ := newSeamDB(t)
	p := Periodic{Slug: slug, Kind: slug, Queue: reconcileQueue, Cron: "0 6 * * *"}

	require.NoError(t, DeclarePeriodic(ctxAt(now), db, p))
	got := viewOf(t, db, slug, now)
	assert.False(t, got.Active, "a periodic first declared inactive starts inactive")
	assert.Equal(t, flywheel.CatchUpLatest, got.CatchUp)
	assert.Equal(t, "0 6 * * *", got.Cron)
	assert.Equal(t, reconcileQueue, got.Queue)
	first := got.NextRunAt

	p.Active = true
	require.NoError(t, DeclarePeriodic(ctxAt(now.Add(48*time.Hour)), db, p))
	got = viewOf(t, db, slug, now)
	assert.True(t, got.Active)
	assert.Equal(t, first, got.NextRunAt, "an unchanged schedule keeps its cursor")
}

// TestDeclarePeriodic_ErrorNamesTheSlug: a declaration that cannot land says
// which send is not scheduled.
func TestDeclarePeriodic_ErrorNamesTheSlug(t *testing.T) {
	t.Parallel()
	db, _ := newSeamDB(t)

	err := DeclarePeriodic(ctxAt(reconcileNow()), db, Periodic{Slug: "seam-periodic", Kind: "k", Cron: "not a cron"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `declare periodic "seam-periodic"`)
}

// TestNoDirectPeriodicDeclaration is the structural half of the bounded
// catch-up. The policy is a property of each periodic, and go-flywheel's default
// replays up to ten missed occurrences, so a daemon added later that declares its
// periodic directly would greet a user back from a week offline with a week of
// messages. Like TestNoDirectFlywheelMigrate it reads the AST of every non-test
// file; naming the spec type is enough to fail, which also covers a declaration
// handed to the scheduler's own config.
func TestNoDirectPeriodicDeclaration(t *testing.T) {
	moduleRoot, err := filepath.Abs(filepath.Join("..", ".."))
	require.NoError(t, err)
	paths, err := productionGoFiles(moduleRoot)
	require.NoError(t, err)
	require.Contains(t, paths, periodicHelperFile, "the walk must reach the helper it exempts")

	fset := token.NewFileSet()
	for _, rel := range paths {
		if rel == periodicHelperFile {
			continue
		}
		file, parseErr := parser.ParseFile(fset, filepath.Join(moduleRoot, rel), nil, 0)
		require.NoError(t, parseErr, "parse %s", rel)
		locals := flywheelIdents(file)
		ast.Inspect(file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "UpsertPeriodic" && sel.Sel.Name != "PeriodicSpec") {
				return true
			}
			if pkg, isIdent := sel.X.(*ast.Ident); isIdent && slices.Contains(locals, pkg.Name) {
				t.Errorf("%s:%d uses %s.%s directly — declare it through flynode.DeclarePeriodic, "+
					"which bounds the catch-up after an outage to one late send",
					rel, fset.Position(sel.Pos()).Line, pkg.Name, sel.Sel.Name)
			}
			return true
		})
	}
}
