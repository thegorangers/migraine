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
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("init called")
		fmt.Println(viper.GetString("strategy"))
		fmt.Println(viper.GetString("source"))
		return nil
	},
}

func init() {
	rootCmd.AddCommand(initCmd)

}
