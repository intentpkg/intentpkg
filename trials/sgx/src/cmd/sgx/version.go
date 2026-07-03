package main

import (
	"os"

	"github.com/spf13/cobra"

	"example.com/sgx/internal/output"
	"example.com/sgx/internal/version"
)

// versionCmd implements `sgx version`. It is depth-1 (a top-level
// command, not a group). The envelope command field is the bare name
// `version` per spec patterns "depth-1 top-level commands use the
// bare name".
var versionCmd = &cobra.Command{
	Use:           "version",
	Short:         "print build version and runtime metadata",
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		info := version.Current()
		fmt := effectiveFormat()
		return output.EmitSuccess(os.Stdout, "version", nil, info, nil, fmt)
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
