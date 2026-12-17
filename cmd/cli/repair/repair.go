package repair

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
	repairuc "github.com/thegorangers/migraine/internal/usecases/repair"
	"github.com/thegorangers/migraine/internal/utils/prompt"
)

const (
	commandName        = "repair"
	listCommandName    = "list"
	resolveCommandName = "resolve"

	idFlag      = "id"
	outcomeFlag = "outcome"
	yesFlag     = "yes"
)

type repoOpener func(ctx context.Context, dsn string) (repairuc.Repository, func(), error)

// NewCommand creates the repair command with list and resolve subcommands.
func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	return newCommand(v, openRepo)
}

func newCommand(v *viper.Viper, open repoOpener) (*cobra.Command, error) {
	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:           commandName,
		Short:         "Inspect and resolve non-transactional repair markers",
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	//nolint:exhaustruct
	listCmd := &cobra.Command{
		Use:           listCommandName,
		Short:         "List unresolved repair operations",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE:          runList(v, open),
	}

	id := ""
	outcome := ""
	autoYes := false

	//nolint:exhaustruct
	resolveCmd := &cobra.Command{
		Use:           resolveCommandName,
		Short:         "Resolve a repair operation by UUID",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runResolve(cmd, v, open, id, outcome, autoYes)
		},
	}
	resolveCmd.Flags().StringVar(&id, idFlag, "", "UUID of the repair operation (see 'migraine repair list')")
	resolveCmd.Flags().StringVar(&outcome, outcomeFlag, "", "Confirmed outcome: completed|not-completed")
	resolveCmd.Flags().BoolVarP(&autoYes, yesFlag, "y", false, "Automatic yes to prompts; assume \"yes\" as answer")

	cmd.AddCommand(listCmd, resolveCmd)

	return cmd, nil
}

func openRepo(ctx context.Context, dsn string) (repairuc.Repository, func(), error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	return migraine.NewRepo(pool), pool.Close, nil
}

func runList(v *viper.Viper, open repoOpener) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, _ []string) error {
		repo, closeRepo, err := open(cmd.Context(), v.GetString(consts.DSNFlag))
		if err != nil {
			return err
		}
		defer closeRepo()

		ops, err := repairuc.New(repo).List(cmd.Context())
		if err != nil {
			return err
		}

		renderList(cmd.OutOrStdout(), ops)

		return nil
	}
}

func renderList(w io.Writer, ops []migraine.RepairOperation) {
	if len(ops) == 0 {
		_, _ = fmt.Fprintln(w, "No unresolved repair operations.")

		return
	}

	const tabPadding = 2

	tw := tabwriter.NewWriter(w, 0, 0, tabPadding, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tDIRECTION\tNAME\tTAG\tCREATED AT")

	for _, op := range ops {
		created := "-"
		if !op.CreatedAt.IsZero() {
			created = op.CreatedAt.UTC().Format(time.RFC3339)
		}

		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", op.ID, op.Direction, op.Name, op.Tag, created)
	}

	_ = tw.Flush()
}

func runResolve(
	cmd *cobra.Command,
	v *viper.Viper,
	open repoOpener,
	rawID, rawOutcome string,
	autoYes bool,
) error {
	if strings.TrimSpace(rawID) == "" {
		return errors.New("--id is required (resolve by migration name is not supported)")
	}

	id, err := uuid.Parse(rawID)
	if err != nil {
		return fmt.Errorf("invalid repair operation id %q: must be a UUID", rawID)
	}

	outcome, err := repairuc.ParseOutcome(rawOutcome)
	if err != nil {
		return err
	}

	repo, closeRepo, err := open(cmd.Context(), v.GetString(consts.DSNFlag))
	if err != nil {
		return err
	}
	defer closeRepo()

	uc := repairuc.New(repo,
		repairuc.WithConfirmFunc(confirmFunc(cmd, autoYes)),
		repairuc.WithOutput(cmd.OutOrStdout()),
	)

	return uc.Resolve(cmd.Context(), id, outcome)
}

func confirmFunc(cmd *cobra.Command, autoYes bool) func(context.Context) bool {
	if autoYes {
		return func(context.Context) bool { return true }
	}

	confirmPrompt := prompt.New(
		prompt.WithAutoReadStdin[bool](),
		prompt.WithReader[bool](cmd.InOrStdin()),
		prompt.WithChallenge(func(s string) bool {
			return slices.Contains([]string{"y", "yes"}, strings.TrimSpace(strings.ToLower(s)))
		}),
	)

	return func(ctx context.Context) bool {
		_, _ = fmt.Fprint(cmd.OutOrStdout(), "Apply this repair resolution? [y/N]: ")

		return confirmPrompt.Prompt(ctx)
	}
}
