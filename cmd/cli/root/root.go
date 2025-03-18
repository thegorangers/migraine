package root

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/datastruct"
)

func NewCommand(_ context.Context, v *viper.Viper) (*cobra.Command, error) {
	const commandName = "migraine"

	// nolint: exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "The best medicine for migraine with migrations",
	}

	var cfgFile string
	cmd.Flags().StringVar(&cfgFile, datastruct.ConfigFlag, "migraine.yaml", "config file")

	cmd.PersistentFlags().String(datastruct.StrategyFlag, "", "Migration strategy. One of: migraine|golang-migrate|goose|etc")
	cmd.PersistentFlags().String(datastruct.DSNFlag, "", "DSN string for your database")
	cmd.PersistentFlags().String(datastruct.SourceFlag, "", "Your migrations source type. One of: file|s3|etc")
	cmd.PersistentFlags().String(datastruct.ModeFlag, "", "Migration mode. One of change-set|plain")

	if err := v.BindPFlags(cmd.PersistentFlags()); err != nil {
		fmt.Println(err)
	}

	v.SetDefault("strategy", "migraine")
	v.SetDefault("dsn", "postgres://postgres:postgres@localhost:5432/test_db?sslmode=disable")
	v.SetDefault("source", "file")
	v.SetDefault("mode", "change-set")

	v.SetConfigFile(cfgFile)

	v.SetEnvPrefix(datastruct.EnvPrefix)
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		fmt.Println(err)
	}

	fmt.Printf("root NewCommand: %+v\n", v.AllSettings())

	return cmd, nil
}
