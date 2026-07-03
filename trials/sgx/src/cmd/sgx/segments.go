package main

import (
	"github.com/spf13/cobra"
)

var segmentsCmd = &cobra.Command{
	Use:           "segments",
	Short:         "inspect statsig segments",
	SilenceErrors: true,
	SilenceUsage:  true,
}

var segmentsListCmd = &cobra.Command{
	Use:           "list",
	Short:         "list segments (paginated)",
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		return fetchList("segments.list", "/console/v1/segments", nil, nil)
	},
}

var segmentsGetCmd = &cobra.Command{
	Use:           "get <id>",
	Short:         "fetch a single segment",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		return fetchOne("segments.get", "/console/v1/segments/"+id, nil,
			map[string]interface{}{"id": id})
	},
}

func init() {
	segmentsCmd.AddCommand(segmentsListCmd, segmentsGetCmd)
	rootCmd.AddCommand(segmentsCmd)
}
