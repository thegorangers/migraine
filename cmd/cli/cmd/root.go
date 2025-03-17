package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/datastruct"
)

var cfgFile string

var rootCmd = &cobra.Command{
	Use:   "cmd",
	Short: "A brief description of your application",
	Long: `A longer description of migraine cli that spans multiple lines and likely contains
examples and usage of using your application.`,
}

func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)

	rootCmd.Flags().StringVar(&cfgFile, datastruct.ConfigFlag, "migraine.yaml", "config file")

	rootCmd.PersistentFlags().String(datastruct.StrategyFlag, "", "Migration strategy. One of: migraine|golang-migrate|goose|etc")
	rootCmd.PersistentFlags().String(datastruct.DSNFlag, "", "DSN string for your database")
	rootCmd.PersistentFlags().String(datastruct.SourceFlag, "", "Your migrations source type. One of: file|s3|etc")
	rootCmd.PersistentFlags().String(datastruct.ModeFlag, "", "Migration mode. One of change-set|plain")

	viper.SetDefault("strategy", "migraine")
	viper.SetDefault("dsn", "postgres://postgres:postgres@localhost:5432/test_db?sslmode=disable")
	viper.SetDefault("source", "file")
	viper.SetDefault("mode", "change-set")

	_ = viper.BindPFlags(rootCmd.PersistentFlags())
}

func initConfig() {
	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)
	} else {
		viper.AddConfigPath(".")
		viper.SetConfigType("yaml")
		viper.SetConfigName("migraine")
	}

	viper.SetEnvPrefix(datastruct.EnvPrefix)
	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err != nil {
		fmt.Println(err)
	}

	err := viper.WriteConfig()
	if err != nil {
		return
	}
}
