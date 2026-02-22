# Codebase Cleanup & Anti-Pattern Removal Design

## Goal

Remove code duplication, fix anti-patterns, and improve consistency across CLI, internal, and lint layers — organized in 3 waves by complexity.

## Architecture

Three independent waves of changes, each self-contained and committable. Wave 1 fixes obvious issues (quick wins). Wave 2 extracts shared utilities from duplicated code. Wave 3 addresses architectural concerns and test gaps.

## Wave 1: Quick Fixes

### 1.1 Fix context in `create.go`
- **File:** `cmd/cli/create/create.go:62`
- **Problem:** Creates own `signal.NotifyContext(context.Background())` instead of using `cmd.Context()` from cobra
- **Fix:** Replace with `cmd.Context()`, matching apply.go, diff.go, initcmd/init.go

### 1.2 Fix string error matching in `main.go`
- **File:** `cmd/cli/main.go:40`
- **Problem:** `strings.Contains(err.Error(), "unknown command")` — brittle string matching
- **Fix:** Use sentinel error check or wrap cobra's error properly

### 1.3 Remove PreRunE duplicate in `initcmd/init.go`
- **File:** `cmd/cli/initcmd/init.go:27`
- **Problem:** `PreRunE: postRunE(v)` duplicates `PostRunE` — TODO already exists
- **Fix:** Delete PreRunE line

### 1.4 Extract `sanitizeString` to shared package
- **Files:** `cmd/cli/create/create.go:95-97`, `cmd/cli/diff/diff.go:86-88`
- **Problem:** Identical function in two files
- **Fix:** Move to `internal/utils/strings.go`

### 1.5 Fix hardcoded `"dir"` in `lint.go`
- **File:** `cmd/cli/lint/lint.go:54`
- **Problem:** Uses string literal `"dir"` instead of `consts.DirFlag`
- **Fix:** Replace with `consts.DirFlag`

### 1.6 Fix unbound `verboseFlag` in `diff.go`
- **File:** `cmd/cli/diff/diff.go:20, 41`
- **Problem:** Flag registered but never bound to viper
- **Fix:** Bind it or remove if unused

### 1.7 Extract BindPFlag helper
- **Files:** `apply.go`, `create.go`, `diff.go`, `lint.go`
- **Problem:** 15+ lines of repetitive BindPFlag calls per command
- **Fix:** Create utility function `bindFlags(v *viper.Viper, cmd *cobra.Command, flags ...string) error`

## Wave 2: Deduplication

### 2.1 Extract `findFile()` to shared package
- **Files:** `internal/reconciler/states/database/state.go:135-161`, `internal/reconciler/poviders/changelogtodb/file_executor.go:118-144`
- **Problem:** Identical `filepath.Walk` logic duplicated
- **Fix:** Move to `internal/utils/fileutils/find.go`

### 2.2 Extract ANTLR parsing boilerplate
- **Files:** All 15 linters in `pkg/lint/drivers/postgresql/layout/`
- **Problem:** 90+ lines of identical ANTLR setup (NewInputStream, NewLexer, NewTokenStream, NewParser, AddErrorListener, Root())
- **Fix:** Create `pkg/lint/drivers/postgresql/layout/parse.go` with `parseSQL(input string, logger *slog.Logger) (*antlr.CommonTokenStream, antlr.ParseTree)`

### 2.3 Extract token utilities
- **Files:** `operators.go`, `commas.go`, `set_operators.go`, `cte_newline.go`
- **Problem:** `hasHiddenNewlineToLeft/Right`, `prevDefaultToken`, `nextDefaultToken` duplicated 4 times
- **Fix:** Create `pkg/lint/drivers/postgresql/layout/tokens.go` with shared functions

### 2.4 Remove duplicate `ExecuteCommand` type
- **Files:** `apply.go`, `create.go`, `lint.go`, `migrate.go`, `initcmd/init.go` — all define identical type
- **Problem:** Same type alias in 5+ files
- **Fix:** Remove (unused in most places) or define once

## Wave 3: Architecture & Coverage

### 3.1 Consolidate repository interfaces
- **Files:** `apply/option.go` (MigraineRepo), `states/database/state.go` (RevisionRepository), `changelogtodb/file_executor.go` (SQLExecutor)
- **Problem:** 3 overlapping interfaces for similar operations
- **Fix:** Clear hierarchy — SQLExecutor for raw SQL, RevisionRepository for data access, MigraineRepo slim (only what apply layer needs)

### 3.2 Add tests for 6 untested linters
- **Files:** `start_of_file.go`, `end_of_file.go`, `cte_newline.go`, `cte_bracket.go`, `set_operators.go`, `keyword_newline.go`
- **Problem:** 40% of linters have zero test coverage
- **Fix:** Table-driven tests following existing patterns (spacing_test.go, indent_test.go)

### 3.3 Cleanup miscellaneous issues
- Translate Russian comments to English
- Clean test migrations from `changelog.yml`
- Replace `_ = f.Close()` with error logging in `changelog.go`
- Address `exhaustruct` nolint proliferation (17 files)

## Success Criteria

- All existing tests pass
- `task lint` passes
- `task build` succeeds
- Net reduction in lines of code
- Zero code duplication for findFile, ANTLR setup, token utils, sanitizeString
- 6 new linter test files
