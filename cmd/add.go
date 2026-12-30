package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/thereisnotime/sshroute/internal/config"
)

var (
	addHost    string
	addPort    int
	addUser    string
	addKey     string
	addJump    string
	addComment string
	addTags    []string
	addNetwork string
)

var addCmd = &cobra.Command{
	Use:   "add <alias>",
	Short: "Add or update a host in the config",
	Args:  cobra.ExactArgs(1),
	RunE:  runAdd,
}

func runAdd(cmd *cobra.Command, args []string) error {
	alias := args[0]

	doc, err := config.Open(cfgFile)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	params, exists, err := doc.Profile(alias, addNetwork)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	// A new profile takes every flag, defaults included. An existing one only
	// takes the flags given on the command line, so fields add has no flag
	// for (options) and fields left out keep their values.
	given := func(name string) bool { return !exists || cmd.Flags().Changed(name) }
	if given("host") {
		params.Host = addHost
	}
	if given("port") {
		params.Port = addPort
	}
	if given("user") {
		params.User = addUser
	}
	if given("key") {
		params.Key = addKey
	}
	if given("jump") {
		params.Jump = addJump
	}
	if given("comment") {
		params.Comment = addComment
	}
	if given("tags") {
		params.Tags = addTags
	}

	if err := doc.SetProfile(alias, addNetwork, params); err != nil {
		return err
	}

	// When adding a non-default network profile, ensure a "default" profile
	// exists so the config remains valid. If the host is brand new, seed the
	// default from the same params.
	if addNetwork != "default" {
		if _, hasDefault, _ := doc.Profile(alias, "default"); !hasDefault {
			if err := doc.SetProfile(alias, "default", params); err != nil {
				return err
			}
		}
	}

	if err := doc.Write(); err != nil {
		return fmt.Errorf("saving config: %w", err)
	}

	fmt.Printf("Added/updated host %q for network %q\n", alias, addNetwork)
	return nil
}

func init() {
	addCmd.Flags().StringVar(&addHost, "host", "", "target hostname or IP")
	addCmd.Flags().IntVar(&addPort, "port", 22, "SSH port")
	addCmd.Flags().StringVar(&addUser, "user", "", "SSH user")
	addCmd.Flags().StringVar(&addKey, "key", "", "path to identity file")
	addCmd.Flags().StringVar(&addJump, "jump", "", "jump host (ProxyJump)")
	addCmd.Flags().StringVar(&addComment, "comment", "", "descriptive comment for the host")
	addCmd.Flags().StringSliceVar(&addTags, "tags", nil, "comma-separated tags for filtering")
	addCmd.Flags().StringVar(&addNetwork, "network", "default", "network profile to set params for")
	rootCmd.AddCommand(addCmd)
}
