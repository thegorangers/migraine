package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "A brief description of your command",
	Long: `A longer description that spans multiple lines and likely contains examples
and usage of using your command.`,
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("init called")
	},
}

func init() {
	rootCmd.AddCommand(initCmd)

	initCmd.Flags().String("strategy", "migraine", "Migration strategy. One of: migraine|golang-migrate|goose|etc")
	viper.BindPFlag("strategy", initCmd.Flags().Lookup("strategy"))
	initCmd.Flags().String("dsn", "postgres://postgres:postgres@localhost:5432/service_db?sslmode=disable", "DSN string for your database")
	viper.BindPFlag("dsn", initCmd.Flags().Lookup("dsn"))
	initCmd.Flags().String("source", "file", "Your migrations source type. One of: file|s3|etc")
	viper.BindPFlag("source", initCmd.Flags().Lookup("source"))
	initCmd.Flags().String("mode", "change-set", "Migration mode. One of change-set|plain")
	viper.BindPFlag("mode", initCmd.Flags().Lookup("mode"))
}
