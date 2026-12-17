package root

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/cmd/cli/version"
	"github.com/thegorangers/migraine/internal/consts"
)

const (
	DSNFlag    = "dsn"
	SourceFlag = "source"
	ConfigFlag = "config"

	EnvPrefix = "MIGRAINE"
)

func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	const commandName = "migraine"

	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:           commandName,
		Short:         "The best medicine for migraine with migutils",
		Version:       version.Format(),
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			err := v.BindPFlags(cmd.Flags())
			if err != nil {
				return err
			}

			// Pin the config file when --config or MIGRAINE_CONFIG is explicitly
			// present (even if set to the default value); otherwise keep Viper's
			// implicit discovery so files such as migraine.yml load by default.
			_, configEnvSet := os.LookupEnv(EnvPrefix + "_CONFIG")
			if cmd.Flags().Changed(ConfigFlag) || configEnvSet {
				v.SetConfigFile(v.GetString(ConfigFlag))
			}

			err = v.ReadInConfig()
			var notFoundErr viper.ConfigFileNotFoundError

			if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.As(err, &notFoundErr) {
				return err
			}

			// Validate source after CLI, environment and YAML have been merged.
			if source := v.GetString(SourceFlag); source != "" && source != "file" {
				return fmt.Errorf("unsupported source %q: only %q is supported", source, "file")
			}

			slog.SetDefault(slog.New(getLoggerHandler(v)))

			return nil
		},
	}

	// Override cobra's default `{name} version {version}\n` template so
	// `migraine --version` prints the same line as `migraine version`.
	cmd.SetVersionTemplate("{{.Version}}\n")

	return cmd, setConfig(cmd, v)
}

func getLoggerHandler(v *viper.Viper) slog.Handler {
	//nolint:exhaustruct
	opts := &slog.HandlerOptions{
		AddSource: v.GetBool("logger.add_source"),
		Level:     slog.Level(v.GetInt("logger.level")),
	}

	switch v.GetString("logger.handler") {
	case consts.LoggerHandlerJSON:
		return slog.NewJSONHandler(os.Stdout, opts)
	default:
		return slog.NewTextHandler(os.Stdout, opts)
	}
}

func setConfig(cmd *cobra.Command, v *viper.Viper) error {
	cmd.PersistentFlags().StringP(ConfigFlag, "c", consts.MigraineConfigFileName, "config file")
	cmd.PersistentFlags().String(DSNFlag, "", "DSN string for your db")
	cmd.PersistentFlags().StringP(SourceFlag, "s", "", "Your migutils source type (only \"file\" is supported)")

	err := v.BindPFlag(ConfigFlag, cmd.PersistentFlags().Lookup(ConfigFlag))
	if err != nil {
		return err
	}

	err = v.BindPFlag(DSNFlag, cmd.PersistentFlags().Lookup(DSNFlag))
	if err != nil {
		return err
	}

	err = v.BindPFlag(SourceFlag, cmd.PersistentFlags().Lookup(SourceFlag))
	if err != nil {
		return err
	}

	v.SetDefault(DSNFlag, "")
	v.SetDefault(SourceFlag, "file")

	v.AddConfigPath(".")
	v.SetConfigName("migraine")
	v.SetConfigType("yaml")

	v.SetEnvPrefix(EnvPrefix)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	return nil
}
