package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/thegorangers/migraine/cmd/cli/apply"
	"github.com/thegorangers/migraine/cmd/cli/create"
	"github.com/thegorangers/migraine/cmd/cli/diff"
	fmtcmd "github.com/thegorangers/migraine/cmd/cli/fmt"
	"github.com/thegorangers/migraine/cmd/cli/initcmd"
	"github.com/thegorangers/migraine/cmd/cli/lint"
	"github.com/thegorangers/migraine/cmd/cli/migrate"
	"github.com/thegorangers/migraine/cmd/cli/repair"
	"github.com/thegorangers/migraine/cmd/cli/root"
	"github.com/thegorangers/migraine/cmd/cli/version"
	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/utils"
)

var cliBinary string //nolint:gochecknoglobals // built once in TestMain and shared by subprocess tests

func TestMain(m *testing.M) {
	_, b, _, _ := runtime.Caller(0) //nolint:dogsled // runtime.Caller's shape is fixed; only the file is needed
	rootDir := filepath.Join(filepath.Dir(b), "../..")

	err := os.Chdir(rootDir)
	if err != nil {
		panic(err)
	}

	tmpDir, err := os.MkdirTemp("", "migraine-cli-test-")
	if err != nil {
		panic(err)
	}

	cliBinary = filepath.Join(tmpDir, "migraine")
	// G204: cliBinary is created by os.MkdirTemp above, not from user input.
	build := exec.CommandContext(context.Background(), "go", "build", "-o", cliBinary, "./cmd/cli")

	out, buildErr := build.CombinedOutput()
	if buildErr != nil {
		fmt.Fprintf(os.Stderr, "failed to build CLI: %v\n%s", buildErr, out)

		_ = os.RemoveAll(tmpDir)

		os.Exit(1)
	}

	code := m.Run()
	_ = os.RemoveAll(tmpDir)

	os.Exit(code)
}

type cliResult struct {
	exitCode int
	stdout   string
	stderr   string
}

// TestCLIContracts exercises the compiled migraine binary as a user runs it:
// help output, strict catalogue enforcement before any write, repair listing,
// exit codes for unknown commands, and SIGINT cancellation.
func TestCLIContracts(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name     string
		run      func(t *testing.T, pgDSN string) cliResult
		wantCode int
		wantOut  []string
	}{
		{
			name: "apply help documents read-only catalogue and rollback sources",
			run: func(t *testing.T, _ string) cliResult {
				t.Helper()

				return runCLI(t, "apply", "--help")
			},
			wantCode: 0,
			wantOut: []string{
				"Apply never writes changelog.yml",
				"--history-dir",
				"--allow-mixed-rollback-sources",
			},
		},
		{
			name: "strict apply rejects a missing hash without rewriting changelog.yml",
			run: func(t *testing.T, pgDSN string) cliResult {
				t.Helper()

				upSQL := "CREATE TABLE orders (id int);\n"
				dir := t.TempDir()
				changelog := "version: v1.2.3\n" +
					"revisions:\n" +
					"  - name: 0001_orders\n" +
					"    hash:\n" +
					"      up: " + utils.CalcH2([]byte(upSQL)) + "\n" +
					"  - name: 0002_items\n"
				changelogPath := filepath.Join(dir, consts.ChangeLogFileName)

				require.NoError(t, os.WriteFile(
					filepath.Join(dir, "0001_orders.up.sql"), []byte(upSQL), 0o600))
				require.NoError(t, os.WriteFile(
					filepath.Join(dir, "0002_items.up.sql"), []byte("CREATE TABLE items (id int);\n"), 0o600))
				require.NoError(t, os.WriteFile(changelogPath, []byte(changelog), 0o600))

				res := runCLI(t, "apply", "-d", dir, "--tag", "v1.2.3", "--yes", "--dsn", pgDSN)

				after, err := os.ReadFile(changelogPath)
				require.NoError(t, err)
				require.Equal(t, changelog, string(after), "rejected apply must leave changelog.yml untouched")

				return res
			},
			wantCode: 1,
			wantOut:  []string{"0002_items", "has no up hash yet"},
		},
		{
			name: "repair list connects to the configured DSN and reports empty journal",
			run: func(t *testing.T, pgDSN string) cliResult {
				t.Helper()

				return runCLI(t, "repair", "list", "--dsn", pgDSN)
			},
			wantCode: 0,
			wantOut:  []string{"No unresolved repair operations."},
		},
		{
			name: "unknown command exits 127",
			run: func(t *testing.T, _ string) cliResult {
				t.Helper()

				return runCLI(t, "rollout", "undo")
			},
			wantCode: 127,
		},
		{
			name: "obsolete up command exits 127",
			run: func(t *testing.T, _ string) cliResult {
				t.Helper()

				return runCLI(t, "up")
			},
			wantCode: 127,
		},
		{
			name:     "SIGINT while waiting for confirmation exits 130",
			run:      runCancelledDiff,
			wantCode: 130,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dsn := startFakePostgres(t)
			res := tt.run(t, dsn)

			assert.Equal(t, tt.wantCode, res.exitCode, "stderr:\n%s\nstdout:\n%s", res.stderr, res.stdout)

			for _, want := range tt.wantOut {
				assert.Contains(t, res.stdout, want, "stderr:\n%s", res.stderr)
			}
		})
	}
}

// TestDocsCommandExamples checks that every `migraine ...` invocation shown in
// README.md, docs/**/*.md and Taskfile.yml's run-* tasks names a real
// subcommand and flags that the command actually accepts.
func TestDocsCommandExamples(t *testing.T) {
	t.Parallel()

	rootCmd := newDocCheckRoot(t)

	for _, doc := range docFiles(t) {
		for _, example := range extractMigrationsFromMarkdown(t, doc) {
			assertValidCLIExample(t, rootCmd, doc, example)
		}
	}

	for _, example := range extractTaskfileExamples(t) {
		assertValidCLIExample(t, rootCmd, "Taskfile.yml", example)
	}
}

func newDocCheckRoot(t *testing.T) *cobra.Command {
	t.Helper()

	v := viper.New()
	cmd, err := root.NewCommand(v)
	require.NoError(t, err)

	constructors := []func(*viper.Viper) (*cobra.Command, error){
		version.NewCommand,
		initcmd.NewCommand,
		create.NewCommand,
		lint.NewCommand,
		migrate.NewCommand,
		apply.NewCommand,
		diff.NewCommand,
		fmtcmd.NewCommand,
		repair.NewCommand,
	}
	for _, ctor := range constructors {
		sub, ctorErr := ctor(v)
		require.NoError(t, ctorErr)
		cmd.AddCommand(sub)
	}

	return cmd
}

func runCLI(t *testing.T, args ...string) cliResult {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	// G204: cliBinary is the test-built binary and args come from the test table.
	cmd := exec.CommandContext(ctx, cliBinary, args...)

	var stdout, stderr bytes.Buffer

	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	exitCode := 0

	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			t.Fatalf("failed to run CLI: %v", err)
		}
	}

	return cliResult{exitCode: exitCode, stdout: stdout.String(), stderr: stderr.String()}
}

func runCancelledDiff(t *testing.T, _ string) cliResult {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	reader, writer, err := os.Pipe()
	require.NoError(t, err)

	defer func() {
		_ = reader.Close()
		_ = writer.Close()
	}()

	// G204: cliBinary is the test-built binary; no user input reaches args.
	cmd := exec.CommandContext(ctx, cliBinary, "diff")
	cmd.Stdin = reader

	var stdout bytes.Buffer

	cmd.Stdout = &stdout
	cmd.Stderr = &stdout

	require.NoError(t, cmd.Start())

	// With stdin on a pipe, prompt.Prompt waits on ReadString without echoing
	// the prompt text. Give the binary time to install its signal handler and
	// reach the read, and verify it is blocked rather than already exited.
	// Do not read stdout until after Wait, while the exec copy goroutine runs.
	time.Sleep(200 * time.Millisecond)

	if cmd.ProcessState != nil {
		waitErr := cmd.Wait()
		t.Fatalf("diff exited before SIGINT: %v\n%s", waitErr, stdout.String())
	}

	require.NoError(t, cmd.Process.Signal(os.Interrupt))
	waitErr := cmd.Wait()

	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) {
		return cliResult{exitCode: exitErr.ExitCode(), stdout: stdout.String()}
	}

	t.Fatalf("expected SIGINT to terminate diff, got wait error %v", waitErr)

	return cliResult{}
}

func docFiles(t *testing.T) []string {
	t.Helper()

	var files []string

	require.NoError(t, filepath.WalkDir("docs", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() && path == "docs/internal" {
			return filepath.SkipDir
		}

		if !d.IsDir() && strings.HasSuffix(path, ".md") {
			files = append(files, path)
		}

		return nil
	}))

	return append([]string{"README.md"}, files...)
}

// extractMigrationsFromMarkdown pulls `migraine ...` invocations out of fenced
// code blocks, including YAML `run:` / `- migraine ...` CI steps, docker
// invocations of the published image, and `a && migraine ...` chains.
func extractMigrationsFromMarkdown(t *testing.T, path string) []string {
	t.Helper()

	// G304: path comes from docFiles walking the repository's own docs.
	content, err := os.ReadFile(path)
	require.NoError(t, err)

	var examples []string

	inFence := false

	for line := range strings.SplitSeq(string(content), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence

			continue
		}

		if !inFence {
			continue
		}

		if idx := strings.Index(trimmed, "ghcr.io/thegorangers/migraine"); idx >= 0 {
			fields := strings.Fields(trimmed[idx:])
			if len(fields) > 1 {
				examples = append(examples, "migraine "+strings.Join(fields[1:], " "))
			}

			continue
		}

		if strings.HasPrefix(trimmed, "#") {
			continue
		}

		for segment := range strings.SplitSeq(trimmed, "&&") {
			segment = strings.TrimSpace(segment)
			segment = strings.TrimPrefix(segment, "- ")
			segment = strings.TrimPrefix(segment, "run: ")

			idx := strings.Index(segment, "migraine ")
			if idx < 0 || (idx > 0 && segment[idx-1] == '/') {
				continue
			}

			rest := segment[idx:]
			if idx > 0 && (segment[idx-1] == '\'' || segment[idx-1] == '"') {
				if end := strings.IndexByte(rest[len("migraine"):], segment[idx-1]); end >= 0 {
					rest = strings.TrimSpace(rest[:len("migraine")+end])
				}
			}

			examples = append(examples, rest)
		}
	}

	return examples
}

func extractTaskfileExamples(t *testing.T) []string {
	t.Helper()

	content, err := os.ReadFile("Taskfile.yml")
	require.NoError(t, err)

	var doc struct {
		Tasks map[string]struct {
			Cmds []string `yaml:"cmds"`
		} `yaml:"tasks"`
	}
	require.NoError(t, yaml.Unmarshal(content, &doc))

	var examples []string

	for name, task := range doc.Tasks {
		if !strings.HasPrefix(name, "run-") {
			continue
		}

		for _, cmd := range task.Cmds {
			if idx := strings.Index(cmd, "go run ./..."); idx >= 0 {
				rest := strings.TrimSpace(strings.TrimPrefix(cmd[idx:], "go run ./..."))
				examples = append(examples, "migraine "+rest)
			}
		}
	}

	return examples
}

func assertValidCLIExample(t *testing.T, rootCmd *cobra.Command, source, example string) {
	t.Helper()

	example = stripInlineComment(example)
	if example == "migraine" {
		return
	}

	tokens := splitExampleTokens(example)
	if len(tokens) < 2 || tokens[0] != "migraine" {
		return
	}

	args := tokens[1:]

	cmd, remaining, err := rootCmd.Find(args)
	require.NoError(t, err, "%s: unknown subcommand in `%s`", source, example)

	if cmd == rootCmd {
		t.Errorf("%s: unknown subcommand in `%s`", source, example)

		return
	}

	for i := 0; i < len(remaining); i++ {
		tok := remaining[i]
		switch {
		case tok == "[flags]" || strings.HasPrefix(tok, "[--"):
			continue
		case strings.HasPrefix(tok, "--"):
			flagName, _, _ := strings.Cut(tok[2:], "=")

			flag := cmd.Flags().Lookup(flagName)
			if flag == nil {
				flag = cmd.InheritedFlags().Lookup(flagName)
			}

			if !assert.NotNil(t, flag, "%s: unknown flag --%s in `%s`", source, flagName, example) {
				continue
			}

			if !strings.Contains(tok, "=") && flag.NoOptDefVal == "" {
				i++
			}
		case strings.HasPrefix(tok, "-") && len(tok) == 2:
			flag := cmd.Flags().ShorthandLookup(tok[1:2])
			if flag == nil {
				flag = cmd.InheritedFlags().ShorthandLookup(tok[1:2])
			}

			if !assert.NotNil(t, flag, "%s: unknown flag %s in `%s`", source, tok, example) {
				continue
			}

			if flag.NoOptDefVal == "" {
				i++
			}
		}
	}
}

func stripInlineComment(line string) string {
	if before, _, ok := strings.Cut(line, " #"); ok {
		return strings.TrimSpace(before)
	}

	return strings.TrimSpace(line)
}

// splitExampleTokens splits on whitespace while keeping quoted strings and
// GitHub/GitLab expressions such as "${{ github.ref_name }}" together.
func splitExampleTokens(example string) []string {
	var (
		tokens  []string
		current strings.Builder
		quote   rune
	)

	for _, r := range example {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote == 0 && (r == '\'' || r == '"'):
			quote = r
		case quote == 0 && (r == ' ' || r == '\t'):
			if current.Len() > 0 {
				tokens = append(tokens, current.String())
				current.Reset()
			}
		default:
			current.WriteRune(r)
		}
	}

	if current.Len() > 0 {
		tokens = append(tokens, current.String())
	}

	return tokens
}

// startFakePostgres answers just enough of the PostgreSQL wire protocol for
// apply's pre-confirmation reads: the advisory lock succeeds and the tracking
// tables report SQLSTATE 42P01 (undefined_table), which the repository treats
// as an empty state. No Docker or real database is needed for unit tests.
func startFakePostgres(t *testing.T) string {
	t.Helper()

	var lc net.ListenConfig

	listener, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	var wg sync.WaitGroup
	t.Cleanup(wg.Wait)

	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}

			wg.Go(func() { serveFakePG(conn) })
		}
	}()

	host, port, err := net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)

	return "postgres://postgres@" + net.JoinHostPort(host, port) + "/postgres?sslmode=disable"
}

type fakePGState struct {
	query  string
	failed bool
}

func serveFakePG(conn net.Conn) {
	defer func() { _ = conn.Close() }()

	var state fakePGState

	for {
		msgType, payload, err := readPGMessage(conn)
		if err != nil {
			return
		}

		// After an extended-protocol error, PostgreSQL skips everything until
		// Sync, which emits the single ReadyForQuery that ends the error state.
		if state.failed && msgType != 'S' && msgType != 'X' {
			continue
		}

		keepGoing, err := handleFakePGMessage(conn, &state, msgType, payload)
		if err != nil || !keepGoing {
			return
		}
	}
}

func handleFakePGMessage(conn net.Conn, state *fakePGState, msgType byte, payload []byte) (bool, error) {
	switch msgType {
	case 0: // StartupMessage or SSLRequest
		if len(payload) >= 4 && binary.BigEndian.Uint32(payload[:4]) == 80877103 {
			_, err := conn.Write([]byte{'N'})

			return true, err
		}

		return true, writePGStartupOk(conn)
	case 'P': // Parse: destination name (cstring) + query (cstring)
		if _, rest, ok := bytes.Cut(payload, []byte{0}); ok {
			if before, _, ok := bytes.Cut(rest, []byte{0}); ok {
				state.query = string(before)
			}
		}

		return true, writePGMessage(conn, '1', nil)
	case 'B': // Bind
		return true, writePGMessage(conn, '2', nil)
	case 'D': // Describe: ParameterDescription followed by NoData
		err := writePGParameterDescription(conn, state.query)
		if err != nil {
			return true, err
		}

		return true, writePGMessage(conn, 'n', nil)
	case 'E': // Execute
		failed, err := writePGExecute(conn, state.query)
		state.failed = failed

		return true, err
	case 'S': // Sync
		state.failed = false

		return true, writePGMessage(conn, 'Z', []byte{'I'})
	case 'H': // Flush
		return true, nil
	case 'C': // Close
		return true, writePGMessage(conn, '3', nil)
	case 'X': // Terminate
		return false, nil
	default:
		return true, nil
	}
}

func readPGMessage(r io.Reader) (byte, []byte, error) {
	// A StartupMessage begins with its 32-bit length (8..64 bytes in practice),
	// whereas a regular message begins with a type byte ('P', 'B', 'E', ...),
	// so reading those four bytes as a uint32 yields a value >= 0x43000000.
	var first4 [4]byte

	_, err := io.ReadFull(r, first4[:])
	if err != nil {
		return 0, nil, err
	}

	if length := binary.BigEndian.Uint32(first4[:]); length >= 4 && length <= 1<<16 {
		payload := make([]byte, length-4)
		_, err := io.ReadFull(r, payload)

		return 0, payload, err
	}

	var lastLenByte [1]byte

	_, err = io.ReadFull(r, lastLenByte[:])
	if err != nil {
		return 0, nil, err
	}

	length := binary.BigEndian.Uint32(append(first4[1:], lastLenByte[0]))
	if length < 4 || length > 1<<20 {
		return 0, nil, fmt.Errorf("unexpected message length %d", length)
	}

	payload := make([]byte, length-4)
	_, err = io.ReadFull(r, payload)

	return first4[0], payload, err
}

func writePGMessage(w io.Writer, msgType byte, payload []byte) error {
	buf := make([]byte, 5+len(payload))
	buf[0] = msgType
	binary.BigEndian.PutUint32(buf[1:5], uint32(4+len(payload))) //nolint:gosec // test payloads are tiny
	copy(buf[5:], payload)
	_, err := w.Write(buf)

	return err
}

func writePGStartupOk(w io.Writer) error {
	// AuthenticationOk
	err := writePGMessage(w, 'R', []byte{0, 0, 0, 0})
	if err != nil {
		return err
	}
	// ParameterStatus server_version=16.0
	params := append([]byte("server_version\x0016.0"), 0)

	err = writePGMessage(w, 'S', params)
	if err != nil {
		return err
	}
	// BackendKeyData
	err = writePGMessage(w, 'K', make([]byte, 8))
	if err != nil {
		return err
	}

	return writePGMessage(w, 'Z', []byte{'I'})
}

func writePGParameterDescription(w io.Writer, query string) error {
	var payload []byte
	if strings.Contains(query, "$1") {
		payload = binary.BigEndian.AppendUint32(payload, 1)
		payload = binary.BigEndian.AppendUint32(payload, 20) // int8, used by pg_advisory_lock
	} else {
		payload = make([]byte, 4)
	}

	return writePGMessage(w, 't', payload)
}

func writePGExecute(w io.Writer, query string) (bool, error) {
	if strings.Contains(query, "pg_advisory_lock") || strings.Contains(query, "pg_advisory_unlock") {
		return false, writePGMessage(w, 'C', append([]byte("SELECT 1"), 0))
	}

	// SQLSTATE 42P01 (undefined_table) tells the repository the tracking schema
	// has not been created yet, which reads as empty state before confirmation.
	var fields []byte
	for _, kv := range [][2]string{
		{"S", "ERROR"},
		{"V", "ERROR"},
		{"C", "42P01"},
		{"M", "relation does not exist"},
	} {
		fields = append(fields, kv[0][0])
		fields = append(fields, kv[1]...)
		fields = append(fields, 0)
	}

	fields = append(fields, 0)

	return true, writePGMessage(w, 'E', fields)
}
