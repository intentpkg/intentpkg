package main

import (
	"github.com/spf13/cobra"
)

var layersCmd = &cobra.Command{
	Use:           "layers",
	Short:         "inspect statsig layers",
	SilenceErrors: true,
	SilenceUsage:  true,
}

var layersListCmd = &cobra.Command{
	Use:           "list",
	Short:         "list layers (single page)",
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		// layers list is single-GET only — no auto-pagination.
		return fetchOne("layers.list", "/console/v1/layers", nil, nil)
	},
}

var layersGetCmd = &cobra.Command{
	Use:           "get <id>",
	Short:         "fetch a single layer",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		return fetchOne("layers.get", "/console/v1/layers/"+id, nil,
			map[string]interface{}{"id": id})
	},
}

var layersExperimentsCmd = &cobra.Command{
	Use:           "experiments <id>",
	Short:         "list experiments in a layer",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		return fetchOne("layers.experiments", "/console/v1/layers/"+id+"/experiments", nil,
			map[string]interface{}{"id": id})
	},
}

func init() {
	layersCmd.AddCommand(layersListCmd, layersGetCmd, layersExperimentsCmd)
	rootCmd.AddCommand(layersCmd)
}
