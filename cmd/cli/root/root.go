package root

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/datastruct"
)

const (
	StrategyFlag = "strategy"
	DSNFlag      = "dsn"
	SourceFlag   = "source"
	ModeFlag     = "mode"
	ConfigFlag   = "config"

	EnvPrefix = "MIGRAINE"
)

func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	const commandName = "migraine"

	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:           commandName,
		Short:         "The best medicine for migraine with migutils",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if err := v.ReadInConfig(); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}

			if err := v.BindPFlags(cmd.Flags()); err != nil {
				return err
			}

			slog.SetDefault(slog.New(getLoggerHandler(v)))

			return nil
		},
	}

	return cmd, setConfig(cmd, v)
}

func getLoggerHandler(v *viper.Viper) slog.Handler {
	//nolint:exhaustruct
	opts := &slog.HandlerOptions{
		AddSource: v.GetBool("logger.add_source"),
		Level:     slog.Level(v.GetInt("logger.level")), // TODO уровень логирования из конфига
	}

	opts.Level = slog.LevelDebug // TODO убрать когда верхняя тудушка будет готова

	if v.GetString("logger.handler") == datastruct.LoggerHandlerJSON {
		return slog.NewJSONHandler(os.Stdout, opts)
	}

	return slog.NewTextHandler(os.Stdout, opts)
}

func setConfig(cmd *cobra.Command, v *viper.Viper) error {
	var cfgFile string

	cmd.PersistentFlags().StringVarP(&cfgFile, ConfigFlag, "c", "migraine.yaml", "config file")
	cmd.PersistentFlags().String(StrategyFlag, "", "Migration strategy. migraine|golang-migrate|goose|etc")
	cmd.PersistentFlags().String(DSNFlag, "", "DSN string for your db")
	cmd.PersistentFlags().StringP(SourceFlag, "s", "", "Your migutils source type. file|s3|etc")
	cmd.PersistentFlags().StringP(ModeFlag, "m", "", "Migration mode. change-set|plain")

	if err := v.BindPFlag(StrategyFlag, cmd.PersistentFlags().Lookup(StrategyFlag)); err != nil {
		return err
	}

	if err := v.BindPFlag(DSNFlag, cmd.PersistentFlags().Lookup(DSNFlag)); err != nil {
		return err
	}

	if err := v.BindPFlag(SourceFlag, cmd.PersistentFlags().Lookup(SourceFlag)); err != nil {
		return err
	}

	if err := v.BindPFlag(ModeFlag, cmd.PersistentFlags().Lookup(ModeFlag)); err != nil {
		return err
	}

	v.SetDefault(StrategyFlag, "migraine")
	v.SetDefault(DSNFlag, "")
	v.SetDefault(SourceFlag, "file")
	v.SetDefault(ModeFlag, "change-set")

	v.AddConfigPath(".")
	v.SetConfigName("migraine")
	v.SetConfigType("yaml")
	v.SetConfigFile(cfgFile)

	v.SetEnvPrefix(EnvPrefix)
	v.AutomaticEnv()

	return nil
}
