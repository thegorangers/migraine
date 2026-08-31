package root

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"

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
			err := v.ReadInConfig()
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}

			err = v.BindPFlags(cmd.Flags())
			if err != nil {
				return err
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
	var cfgFile string

	cmd.PersistentFlags().StringVarP(&cfgFile, ConfigFlag, "c", consts.MigraineConfigFileName, "config file")
	cmd.PersistentFlags().String(DSNFlag, "", "DSN string for your db")
	cmd.PersistentFlags().StringP(SourceFlag, "s", "", "Your migutils source type. file|s3|etc")

	err := v.BindPFlag(DSNFlag, cmd.PersistentFlags().Lookup(DSNFlag))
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
	v.SetConfigFile(cfgFile)

	v.SetEnvPrefix(EnvPrefix)
	v.AutomaticEnv()

	return nil
}
