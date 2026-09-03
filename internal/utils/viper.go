package utils

import (
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// BindFlags binds multiple command flags to viper. Each flag name must be already registered on cmd.
func BindFlags(v *viper.Viper, cmd *cobra.Command, flags ...string) error {
	for _, flag := range flags {
		err := v.BindPFlag(flag, cmd.Flags().Lookup(flag))
		if err != nil {
			return err
		}
	}

	return nil
}
