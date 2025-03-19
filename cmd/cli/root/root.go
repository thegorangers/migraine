package root

import (
	"context"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/datastruct"
)

func NewCommand(_ context.Context, v *viper.Viper) (*cobra.Command, error) {
	const commandName = "migraine"

	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "The best medicine for migraine with migrations",
	}

	return cmd, setConfig(cmd, v)
}

func setConfig(cmd *cobra.Command, v *viper.Viper) error {
	var cfgFile string

	cmd.Flags().StringVar(&cfgFile, datastruct.ConfigFlag, "migraine.yaml", "config file")

	cmd.PersistentFlags().String(datastruct.StrategyFlag, "", "Migration strategy. migraine|golang-migrate|goose|etc")
	cmd.PersistentFlags().String(datastruct.DSNFlag, "", "DSN string for your db")
	cmd.PersistentFlags().String(datastruct.SourceFlag, "", "Your migrations source type. file|s3|etc")
	cmd.PersistentFlags().String(datastruct.ModeFlag, "", "Migration mode. change-set|plain")

	if err := v.BindPFlags(cmd.PersistentFlags()); err != nil {
		return err
	}

	v.SetDefault("strategy", "migraine")
	v.SetDefault("dsn", "postgres://postgres:postgres@localhost:5432/service_test?sslmode=disable")
	v.SetDefault("source", "file")
	v.SetDefault("mode", "change-set")

	v.SetConfigFile(cfgFile)

	v.SetEnvPrefix(datastruct.EnvPrefix)
	v.AutomaticEnv()

	return v.ReadInConfig()
}
