# Codebase Cleanup Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Remove code duplication, fix anti-patterns, and improve consistency across CLI, internal, and lint layers.

**Architecture:** Three waves of changes by complexity. Wave 1 fixes obvious issues (quick wins). Wave 2 extracts shared utilities from duplicated code. Wave 3 addresses interface architecture and cleanup. Each wave is independently committable.

**Tech Stack:** Go 1.24, cobra, viper, ANTLR4, pgx/v5, testify

---

## Wave 1: Quick Fixes

### Task 1: Fix context in create.go

`cmd/cli/create/create.go:60-63` creates its own `signal.NotifyContext(context.Background())` instead of using `cmd.Context()` from cobra. This is inconsistent with all other commands (apply, diff, initcmd) which correctly use `cmd.Context()`.

**Files:**
- Modify: `cmd/cli/create/create.go:60-63`

**Step 1: Fix the context**

Replace lines 60-63:
```go
func runE(v *viper.Viper) ExecuteCommand {
	return func(cmd *cobra.Command, _ []string) error {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
```

With:
```go
func runE(v *viper.Viper) ExecuteCommand {
	return func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
```

**Step 2: Remove unused imports**

Remove these imports from create.go (no longer needed):
- `"context"`
- `"os"`
- `"os/signal"`
- `"syscall"`

**Step 3: Verify**

Run: `go build ./cmd/cli/...`
Expected: SUCCESS

Run: `task test`
Expected: PASS

**Step 4: Commit**

```bash
git add cmd/cli/create/create.go
git commit -m "fix: use cmd.Context() in create command instead of custom signal handler"
```

---

### Task 2: Fix string error matching in main.go

`cmd/cli/main.go:40` uses `strings.Contains(err.Error(), "unknown command")` to detect cobra errors. This is brittle. Replace with a simple check — cobra wraps unknown command errors, so we can check if the error message contains the substring but at least avoid the `strings` import by making a helper or using a different approach.

Since cobra doesn't export a typed error for "unknown command", the pragmatic fix is to keep the string check but extract it into a named function for clarity and make it more robust.

**Files:**
- Modify: `cmd/cli/main.go:37-42`

**Step 1: Replace string matching with a helper**

Replace lines 35-42:
```go
		switch {
		case errors.Is(err, context.Canceled):
			code = consts.CodeScriptTerminated
		case strings.Contains(err.Error(), "unknown command"):
			code = consts.CodeCommandNotFound
		}
```

With:
```go
		switch {
		case errors.Is(err, context.Canceled):
			code = consts.CodeScriptTerminated
		case isUnknownCommandError(err):
			code = consts.CodeCommandNotFound
		}
```

Add the helper function:
```go
func isUnknownCommandError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "unknown command")
}
```

This isolates the fragile check to one place.

**Step 2: Verify**

Run: `go build ./cmd/cli/...`
Expected: SUCCESS

**Step 3: Commit**

```bash
git add cmd/cli/main.go
git commit -m "refactor: extract unknown command error check into helper function"
```

---

### Task 3: Remove PreRunE duplicate in initcmd/init.go

`cmd/cli/initcmd/init.go:27` has `PreRunE: postRunE(v)` with a `// TODO delete` comment. The same function runs in both PreRunE and PostRunE, causing double execution.

**Files:**
- Modify: `cmd/cli/initcmd/init.go:25-29`

**Step 1: Remove PreRunE**

Replace lines 25-29:
```go
		PreRunE:  postRunE(v), // TODO delete
		RunE:     runE(v),
		PostRunE: postRunE(v),
```

With:
```go
		RunE:     runE(v),
		PostRunE: postRunE(v),
```

**Step 2: Verify**

Run: `go build ./cmd/cli/...`
Expected: SUCCESS

Run: `task test`
Expected: PASS

**Step 3: Commit**

```bash
git add cmd/cli/initcmd/init.go
git commit -m "fix: remove duplicate PreRunE in init command"
```

---

### Task 4: Extract sanitizeString to shared package

`sanitizeString` is identically defined in `cmd/cli/create/create.go:95-97` and `cmd/cli/diff/diff.go:82-84`. Extract to a shared utility.

**Files:**
- Create: `internal/utils/sanitize.go`
- Modify: `cmd/cli/create/create.go`
- Modify: `cmd/cli/diff/diff.go`

**Step 1: Create shared utility**

Create `internal/utils/sanitize.go`:
```go
package utils

import "strings"

// SanitizeString normalizes a user input string: trims whitespace, lowercases, replaces spaces with underscores.
func SanitizeString(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(strings.ToLower(s)), " ", "_")
}
```

**Step 2: Update create.go**

Remove the local `sanitizeString` function (lines 95-97) and replace usage at line 70 and 76:
```go
prompt.WithChallenge(utils.SanitizeString),
```

Add import:
```go
"github.com/thegorangers/migraine/internal/utils"
```

Remove `"strings"` import if no longer needed.

**Step 3: Update diff.go**

Remove the local `sanitizeString` function (lines 82-84) and replace usage at line 64:
```go
prompt.WithChallenge(utils.SanitizeString),
```

Add import:
```go
"github.com/thegorangers/migraine/internal/utils"
```

Remove `"strings"` import if no longer needed.

**Step 4: Verify**

Run: `go build ./cmd/cli/...`
Expected: SUCCESS

Run: `task test`
Expected: PASS

**Step 5: Commit**

```bash
git add internal/utils/sanitize.go cmd/cli/create/create.go cmd/cli/diff/diff.go
git commit -m "refactor: extract sanitizeString to shared utility"
```

---

### Task 5: Fix hardcoded "dir" in lint.go

`cmd/cli/lint/lint.go:53` uses string literal `"dir"` instead of `consts.DirFlag`.

**Files:**
- Modify: `cmd/cli/lint/lint.go:53`

**Step 1: Fix the hardcoded string**

Replace line 53:
```go
		lint.WithDirectory(v.GetString("dir")),
```

With:
```go
		lint.WithDirectory(v.GetString(consts.DirFlag)),
```

**Step 2: Verify**

Run: `go build ./cmd/cli/...`
Expected: SUCCESS

**Step 3: Commit**

```bash
git add cmd/cli/lint/lint.go
git commit -m "fix: use consts.DirFlag instead of hardcoded string in lint command"
```

---

### Task 6: Fix unbound verboseFlag in diff.go

`cmd/cli/diff/diff.go:19-20` defines and registers `verboseFlag` but never binds it to viper. Check if it's actually used in the code — if not, remove it.

**Files:**
- Modify: `cmd/cli/diff/diff.go`

**Step 1: Check usage**

Search diff.go for any reference to `verboseFlag` beyond definition and registration. If it's only at lines 19 and 40, it's unused.

**Step 2: Either bind or remove**

If unused in runE — remove the flag entirely:
- Delete `verboseFlag = "verbose"` from const block (line 19)
- Delete `cmd.Flags().BoolP(verboseFlag, "v", false, ...)` (line 40)

If used — add binding:
```go
err = v.BindPFlag(verboseFlag, cmd.Flags().Lookup(verboseFlag))
if err != nil {
    return nil, err
}
```

**Step 3: Verify**

Run: `go build ./cmd/cli/...`
Expected: SUCCESS

**Step 4: Commit**

```bash
git add cmd/cli/diff/diff.go
git commit -m "fix: remove unused verbose flag from diff command"
```

---

### Task 7: Extract BindPFlag helper

Every command repeats the same BindPFlag pattern 2-4 times. Extract a utility.

**Files:**
- Create: `internal/utils/viper.go`
- Modify: `cmd/cli/apply/apply.go`
- Modify: `cmd/cli/create/create.go`
- Modify: `cmd/cli/diff/diff.go`
- Modify: `cmd/cli/lint/lint.go`
- Modify: `cmd/cli/migrate/migrate.go`

**Step 1: Create utility**

Create `internal/utils/viper.go`:
```go
package utils

import (
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// BindFlags binds multiple command flags to viper. Each flag name must be already registered on cmd.
func BindFlags(v *viper.Viper, cmd *cobra.Command, flags ...string) error {
	for _, flag := range flags {
		if err := v.BindPFlag(flag, cmd.Flags().Lookup(flag)); err != nil {
			return err
		}
	}

	return nil
}
```

**Step 2: Update apply.go**

Replace lines 52-69 (4 separate BindPFlag calls) with:
```go
if err := utils.BindFlags(v, cmd, consts.DirFlag, changelogFileFlag, tagFlag, yesFlag); err != nil {
    return nil, err
}
```

Add import `"github.com/thegorangers/migraine/internal/utils"`.

**Step 3: Update create.go**

Replace lines 41-55 (4 separate BindPFlag calls) with:
```go
if err := utils.BindFlags(v, cmd, consts.NameFlag, consts.DirFlag, changelogFileFlag, folderFlag); err != nil {
    return nil, err
}
```

**Step 4: Update diff.go**

Replace the 2 BindPFlag calls with:
```go
if err := utils.BindFlags(v, cmd, consts.DirFlag, changelogFileFlag); err != nil {
    return nil, err
}
```

**Step 5: Update lint.go**

Replace the 2 BindPFlag calls with:
```go
if err := utils.BindFlags(v, cmd, StrictFlag, consts.DirFlag); err != nil {
    return nil, err
}
```

**Step 6: Update migrate/migrate.go**

Replace lines 27-29 with:
```go
if err := utils.BindFlags(v, cmd, consts.DirFlag); err != nil {
    return nil, err
}
```

**Step 7: Verify**

Run: `go build ./cmd/cli/...`
Expected: SUCCESS

Run: `task test`
Expected: PASS

**Step 8: Commit**

```bash
git add internal/utils/viper.go cmd/cli/apply/apply.go cmd/cli/create/create.go cmd/cli/diff/diff.go cmd/cli/lint/lint.go cmd/cli/migrate/migrate.go
git commit -m "refactor: extract BindFlags helper to reduce CLI boilerplate"
```

---

## Wave 2: Deduplication

### Task 8: Extract findFile to shared package

`findFile()` is identically implemented in:
- `internal/reconciler/states/database/state.go:135-159`
- `internal/reconciler/poviders/changelogtodb/file_executor.go:116-140`

Both walk a directory to find a file by name.

**Files:**
- Create: `internal/utils/fileutils.go`
- Modify: `internal/reconciler/states/database/state.go`
- Modify: `internal/reconciler/poviders/changelogtodb/file_executor.go`

**Step 1: Write the test for the shared utility**

Create `internal/utils/fileutils_test.go`:
```go
package utils_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/utils"
)

func TestFindFile(t *testing.T) {
	t.Parallel()

	t.Run("finds file in root directory", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "test.sql"), []byte("sql"), 0o644))

		path, err := utils.FindFile(dir, "test.sql")
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(dir, "test.sql"), path)
	})

	t.Run("finds file in nested directory", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		sub := filepath.Join(dir, "v1.0.0")
		require.NoError(t, os.MkdirAll(sub, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(sub, "migration.up.sql"), []byte("sql"), 0o644))

		path, err := utils.FindFile(dir, "migration.up.sql")
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(sub, "migration.up.sql"), path)
	})

	t.Run("returns error when file not found", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()

		_, err := utils.FindFile(dir, "nonexistent.sql")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("returns error for invalid root", func(t *testing.T) {
		t.Parallel()

		_, err := utils.FindFile("/nonexistent/path", "file.sql")
		assert.Error(t, err)
	})
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/utils/ -run TestFindFile -v`
Expected: FAIL (FindFile not defined)

**Step 3: Create the shared utility**

Create `internal/utils/fileutils.go`:
```go
package utils

import (
	"fmt"
	"os"
	"path/filepath"
)

// FindFile walks the directory tree to find a file by name.
// Returns the full path to the first matching file or an error if not found.
func FindFile(root, fileName string) (string, error) {
	var found string

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() && info.Name() == fileName {
			found = path

			return filepath.SkipAll
		}

		return nil
	})
	if err != nil {
		return "", err
	}

	if found == "" {
		return "", fmt.Errorf("file %s not found in %s", fileName, root)
	}

	return found, nil
}
```

**Step 4: Run tests to verify they pass**

Run: `go test ./internal/utils/ -run TestFindFile -v`
Expected: PASS

**Step 5: Update state.go**

In `internal/reconciler/states/database/state.go`:
- Remove the local `findFile` function (lines 134-159)
- Replace calls at lines 80 and 111:
  ```go
  filePath, err := utils.FindFile(p.migrationDir, fileName)
  ```
- Add import: `"github.com/thegorangers/migraine/internal/utils"`

**Step 6: Update file_executor.go**

In `internal/reconciler/poviders/changelogtodb/file_executor.go`:
- Remove the local `findFile` function (lines 115-140)
- Replace calls at lines 48 and 86:
  ```go
  filePath, err := utils.FindFile(e.migrationDir, fileName)
  ```
- Add import: `"github.com/thegorangers/migraine/internal/utils"`
- Remove unused imports: `"os"`, `"path/filepath"` (check if still needed for other code)

**Step 7: Verify all tests pass**

Run: `task test`
Expected: PASS

**Step 8: Commit**

```bash
git add internal/utils/fileutils.go internal/utils/fileutils_test.go internal/reconciler/states/database/state.go internal/reconciler/poviders/changelogtodb/file_executor.go
git commit -m "refactor: extract findFile to shared utility, remove duplication"
```

---

### Task 9: Extract ANTLR parsing boilerplate

All linters repeat ANTLR setup. There are two patterns:

**Pattern A (Tree Walking)** — used by 7 linters: indent, operators, cte_newline, set_operators, start_of_file, keyword_newline, select_targets:
```go
is := antlr.NewInputStream(input)
lexer := parser.NewPostgreSQLLexer(is)
stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
p := parser.NewPostgreSQLParser(stream)
p.AddErrorListener(NewErrorListener(i.opts.logger))
tree := p.Root()
```

**Pattern B (Token Stream)** — used by 2 linters: commas, end_of_file:
```go
is := antlr.NewInputStream(input)
lexer := parser.NewPostgreSQLLexer(is)
stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
stream.Fill()
tokens := stream.GetAllTokens()
```

**spacing.go** uses a hybrid (stream only, then fills later).

**Files:**
- Create: `pkg/lint/drivers/postgresql/layout/parse.go`
- Modify: all 15 linter files in `pkg/lint/drivers/postgresql/layout/`

**Step 1: Create parse helpers**

Create `pkg/lint/drivers/postgresql/layout/parse.go`:
```go
package layout

import (
	"log/slog"

	"github.com/antlr4-go/antlr/v4"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

// newTokenStream creates a new ANTLR token stream from SQL input.
// Used by all linters as the base for either token-level or tree-based analysis.
func newTokenStream(input string) *antlr.CommonTokenStream {
	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)

	return antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
}

// parseSQL creates a token stream, parses the SQL input, and returns both the stream and parse tree.
// Used by tree-walking linters that need AST traversal.
func parseSQL(input string, logger *slog.Logger) (*antlr.CommonTokenStream, antlr.ParseTree) {
	stream := newTokenStream(input)

	p := parser.NewPostgreSQLParser(stream)
	p.AddErrorListener(NewErrorListener(logger))

	return stream, p.Root()
}
```

**Step 2: Update Pattern A linters (7 files)**

For each of: `indent.go`, `operators.go`, `cte_newline.go`, `set_operators.go`, `start_of_file.go`, `keyword_newline.go`, `select_targets.go`:

Replace the 6-line ANTLR setup block with:
```go
stream, tree := parseSQL(input, i.opts.logger)
```

Remove any now-unused imports of `antlr` or `parser` packages (only if no other code in the file uses them).

**Step 3: Update Pattern B linters (2 files)**

For `commas.go` and `end_of_file.go`:

Replace the 5-line setup block with:
```go
stream := newTokenStream(input)
stream.Fill()
tokens := stream.GetAllTokens()
```

**Step 4: Update spacing.go**

Replace lines 89-91:
```go
is := antlr.NewInputStream(input)
lexer := parser.NewPostgreSQLLexer(is)
stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
```

With:
```go
stream := newTokenStream(input)
```

**Step 5: Verify**

Run: `go build ./pkg/lint/...`
Expected: SUCCESS

Run: `task test`
Expected: PASS

**Step 6: Commit**

```bash
git add pkg/lint/drivers/postgresql/layout/parse.go pkg/lint/drivers/postgresql/layout/*.go
git commit -m "refactor: extract ANTLR parsing boilerplate into shared helpers"
```

---

### Task 10: Extract token scanning utilities

`hasHiddenNewlineToLeft` and `hasHiddenNewlineToRight` are duplicated between `operators.go` (methods on OperatorsChecker, uses `antlr.TokenStream`) and `commas.go` (methods on Commas, uses `[]antlr.Token`). Unify using `antlr.TokenStream` interface since all checkers have access to the stream.

**Files:**
- Create: `pkg/lint/drivers/postgresql/layout/tokens.go`
- Modify: `pkg/lint/drivers/postgresql/layout/operators.go`
- Modify: `pkg/lint/drivers/postgresql/layout/commas.go`

**Step 1: Create shared token utilities**

Create `pkg/lint/drivers/postgresql/layout/tokens.go`:
```go
package layout

import (
	"github.com/antlr4-go/antlr/v4"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

// hasHiddenNewlineToLeft scans hidden tokens leftward from the given token index.
// Returns true if a newline is found before any non-hidden token.
func hasHiddenNewlineToLeft(tokens antlr.TokenStream, tokenIndex int) bool {
	for j := tokenIndex - 1; j >= 0; j-- {
		tkn := tokens.Get(j)
		if tkn.GetChannel() != antlr.TokenHiddenChannel {
			return false
		}

		if tkn.GetTokenType() == parser.PostgreSQLLexerNewline {
			return true
		}
	}

	return false
}

// hasHiddenNewlineToRight scans hidden tokens rightward from the given token index.
// Returns true if a newline is found before any non-hidden token.
func hasHiddenNewlineToRight(tokens antlr.TokenStream, tokenIndex int) bool {
	for j := tokenIndex + 1; j < tokens.Size(); j++ {
		tkn := tokens.Get(j)
		if tkn.GetChannel() != antlr.TokenHiddenChannel {
			return false
		}

		if tkn.GetTokenType() == parser.PostgreSQLLexerNewline {
			return true
		}
	}

	return false
}
```

**Step 2: Update operators.go**

Remove methods `hasHiddenNewlineToLeft` and `hasHiddenNewlineToRight` from `OperatorsChecker` (lines 127-154).

Update call sites in `processingElement` (lines 94-95):
```go
leftNL := hasHiddenNewlineToLeft(c.tokens, token.GetTokenIndex())
rightNL := hasHiddenNewlineToRight(c.tokens, token.GetTokenIndex())
```

**Step 3: Update commas.go**

Remove methods `hasHiddenNewlineToLeft` and `hasHiddenNewlineToRight` from `Commas` (lines 71-90).

Update commas.go to use the token stream instead of []Token slice. In the Lint method, replace:
```go
tokens := stream.GetAllTokens()
for key := range tokens {
    ...
    leftNL := i.hasHiddenNewlineToLeft(tokens, key)
    rightNL := i.hasHiddenNewlineToRight(tokens, key)
```

With (using stream directly):
```go
tokens := stream.GetAllTokens()
for key := range tokens {
    ...
    leftNL := hasHiddenNewlineToLeft(stream, tokens[key].GetTokenIndex())
    rightNL := hasHiddenNewlineToRight(stream, tokens[key].GetTokenIndex())
```

**Step 4: Verify**

Run: `go build ./pkg/lint/...`
Expected: SUCCESS

Run: `task test`
Expected: PASS

**Step 5: Commit**

```bash
git add pkg/lint/drivers/postgresql/layout/tokens.go pkg/lint/drivers/postgresql/layout/operators.go pkg/lint/drivers/postgresql/layout/commas.go
git commit -m "refactor: extract token scanning utilities to shared package"
```

---

### Task 11: Remove unused ExecuteCommand type definitions

`ExecuteCommand` is defined identically in 3 files where it's used (create.go, lint.go, initcmd/init.go), differently in main.go, and without use in migrate/migrate.go. Clean up by removing the unused one.

**Files:**
- Modify: `cmd/cli/migrate/migrate.go:11`

**Step 1: Remove unused type**

Delete line 11 from migrate.go:
```go
type ExecuteCommand func(cmd *cobra.Command, _ []string) error
```

**Step 2: Verify**

Run: `go build ./cmd/cli/...`
Expected: SUCCESS

**Step 3: Commit**

```bash
git add cmd/cli/migrate/migrate.go
git commit -m "refactor: remove unused ExecuteCommand type from migrate package"
```

---

## Wave 3: Architecture & Cleanup

### Task 12: Slim down MigraineRepo interface

`internal/usecases/apply/option.go` defines `MigraineRepo` with 7 methods including both high-level methods (GetRevisions, ApplyMigrationFromFile) AND low-level methods (ExecSQL, RecordMigration, DeleteMigration). The low-level methods are only needed by `FileMigrationExecutor`, not by the apply use case directly.

Check if the low-level methods (ExecSQL, RecordMigration, DeleteMigration) are called directly by the apply use case code. If they're only passed through to `FileMigrationExecutor`, consider splitting.

**Files:**
- Modify: `internal/usecases/apply/option.go:21-30`
- Possibly modify: `internal/usecases/apply/apply.go` (the use case itself)

**Step 1: Analyze dependencies**

Read `internal/usecases/apply/apply.go` to understand which MigraineRepo methods are called directly vs passed through. If the apply use case constructs a `FileMigrationExecutor` and passes the repo to it, the low-level methods should be on the executor's interface, not the use case's.

**Step 2: If low-level methods aren't directly called, remove them**

Remove from MigraineRepo interface:
```go
ExecSQL(ctx context.Context, sql string, inTransaction bool) error
RecordMigration(ctx context.Context, tag, name, checksum string) error
DeleteMigration(ctx context.Context, tag, name string) error
```

**Step 3: Verify**

Run: `go build ./...`
Expected: SUCCESS

Run: `task test`
Expected: PASS

**Step 4: Commit**

```bash
git add internal/usecases/apply/option.go
git commit -m "refactor: slim down MigraineRepo interface to only use-case-level methods"
```

---

### Task 13: Fix file close error handling in changelog.go

`internal/domains/changelog.go` has `_ = f.Close()` in two places (lines 60, 72). For WriteTo (line 72), ignoring close errors on writes can lose data (flush failure). For ReadFrom (line 60), it's less critical but still bad practice.

**Files:**
- Modify: `internal/domains/changelog.go:60, 68-80`

**Step 1: Fix WriteTo — use named return for close error**

Replace WriteTo method:
```go
func (c *Changelog) WriteTo(path string) (err error) {
	const yamlIndent = 2

	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("failed to create changelog file: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()

	encoder := yaml.NewEncoder(file)
	encoder.SetIndent(yamlIndent)

	if _err := encoder.Encode(c); _err != nil {
		return fmt.Errorf("failed to encode changelog: %w", _err)
	}

	return nil
}
```

Add import `"errors"` if not present.

**Step 2: Fix ReadFrom — use named return for close error**

Replace ReadFrom close pattern:
```go
func (c *Changelog) ReadFrom(path string) (_ *Changelog, err error) {
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return c, nil
		}

		return nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()

	if _err := yaml.NewDecoder(file).Decode(c); _err != nil {
		return nil, fmt.Errorf("failed to decode changelog: %w", _err)
	}

	return c, nil
}
```

**Step 3: Verify**

Run: `go build ./...`
Expected: SUCCESS

Run: `task test`
Expected: PASS

**Step 4: Commit**

```bash
git add internal/domains/changelog.go
git commit -m "fix: propagate file close errors in changelog read/write"
```

---

### Task 14: Cleanup miscellaneous issues

Address remaining small issues.

**Files:**
- Modify: Various files with Russian comments
- Modify: `migrations/changelog.yml` (clean test data)

**Step 1: Translate Russian comments to English**

Search for Russian comments and translate them:
- `cmd/cli/initcmd/init.go` — if any remain
- `pkg/lint/linter.go:37` — `// TODO добавить динамики` → `// TODO: make driver name configurable`
- `pkg/lint/drivers/postgresql/layout/indent_test.go` — translate TODO comments
- `cmd/cli/main_test.go` — translate comments

**Step 2: Clean test migrations from changelog.yml**

Review `migrations/changelog.yml` and remove placeholder test entries (test2134, test23, test213, test123) if they're not needed for actual tests.

**Step 3: Verify**

Run: `task test`
Expected: PASS

Run: `task lint`
Expected: PASS (or pre-existing issues only)

**Step 4: Commit**

```bash
git add -A
git commit -m "chore: translate Russian comments to English, clean up test data"
```

---

## Summary

| Wave | Tasks | Focus |
|------|-------|-------|
| 1 | 1-7 | Quick fixes: context, errors, flags, sanitize, BindFlags helper |
| 2 | 8-11 | Deduplication: findFile, ANTLR parsing, token utils, unused types |
| 3 | 12-14 | Architecture: interface cleanup, error handling, i18n |

**Expected outcomes:**
- ~100+ lines of duplicated code removed
- Centralized ANTLR setup (single point of change for grammar updates)
- Consistent context/signal handling across all commands
- Proper file close error handling
- Cleaner, more maintainable CLI layer
