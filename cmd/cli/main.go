package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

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
)

type ExecuteCommand func(*viper.Viper) (*cobra.Command, error)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	v := viper.New()

	err := execute(ctx, v)
	if err != nil {
		code := consts.CodeGeneralError

		// A command may carry its own exit code when the distinction it
		// draws matters to CI — see `migraine fmt --check`, where "run fmt"
		// and "the command itself failed" must not share a code.
		var coded interface{ ExitCode() int }

		switch {
		case errors.As(err, &coded):
			code = coded.ExitCode()
		case errors.Is(err, context.Canceled):
			code = consts.CodeScriptTerminated
		case isUnknownCommandError(err):
			code = consts.CodeCommandNotFound
		}

		// A command that already reported itself is only asking for an exit
		// code; logging "failure" on top would be noise. Check the innermost
		// error, since main wraps what RunE returns.
		if !isSilent(err) {
			slog.Default().ErrorContext(ctx, "Application failure", slog.Any("error", err), slog.Int("code", code))
		}

		// os.Exit skips deferred calls, so release the signal handler here
		// rather than relying on the defer above.
		stop()
		os.Exit(code) //nolint:gocritic // stop() is called explicitly on the line above
	}
}

// isSilent reports whether err exists only to carry an exit code.
func isSilent(err error) bool {
	for err != nil {
		if err.Error() == "" {
			return true
		}

		err = errors.Unwrap(err)
	}

	return false
}

func isUnknownCommandError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "unknown command")
}

func execute(ctx context.Context, v *viper.Viper) error {
	list := []ExecuteCommand{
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

	rootCmd, err := root.NewCommand(v)
	if err != nil {
		return fmt.Errorf("failed to create root command: %w", err)
	}

	for i := range list {
		cmd, _err := list[i](v)
		if _err != nil {
			return fmt.Errorf("failed to create %d command: %w", i+1, _err)
		}

		rootCmd.AddCommand(cmd)
	}

	_err := rootCmd.ExecuteContext(ctx)
	if _err != nil {
		return fmt.Errorf("command failed: %w", _err)
	}

	return nil
}
