package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/thereisnotime/sshroute/internal/config"
)

var removeCmd = &cobra.Command{
	Use:               "remove <alias>",
	Aliases:           []string{"rm", "delete"},
	Short:             "Remove a host from the config",
	Args:              cobra.ExactArgs(1),
	RunE:              runRemove,
	ValidArgsFunction: completeAliases,
}

func runRemove(cmd *cobra.Command, args []string) error {
	alias := args[0]

	doc, err := config.Open(cfgFile)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	if !doc.RemoveHost(alias) {
		return fmt.Errorf("host %q not found in config", alias)
	}

	if err := doc.Write(); err != nil {
		return fmt.Errorf("saving config: %w", err)
	}

	fmt.Printf("Removed host %q\n", alias)
	return nil
}

func init() {
	rootCmd.AddCommand(removeCmd)
}
