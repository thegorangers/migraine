package cmd

import (
	"github.com/spf13/cobra"
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "A brief description of your command",
	Long: `A longer description that spans multiple lines and likely contains examples
and usage of using your command.`,
	RunE: runInit,
}

func init() {
	rootCmd.AddCommand(initCmd)

}

func runInit(cmd *cobra.Command, args []string) error {
	// TODO seed config file if no config flags/envs/file
	// TODO validate config after writing
	return nil
}
