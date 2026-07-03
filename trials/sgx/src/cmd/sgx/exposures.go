package main

import (
	"net/url"
	"os"

	"github.com/spf13/cobra"

	"example.com/sgx/internal/output"
)

type exposuresFlagsT struct {
	Experiments string
	Gates       string
	Configs     string
}

var exposuresFlags exposuresFlagsT

var exposuresCmd = &cobra.Command{
	Use:           "exposures",
	Short:         "show global exposure counts (depth-1 top-level)",
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if exposuresFlags.Experiments == "" && exposuresFlags.Gates == "" && exposuresFlags.Configs == "" {
			output.EmitTip(os.Stderr,
				"no filters specified — pass --experiments, --gates, or --configs to scope the counts")
		}
		q := url.Values{}
		setIfNonEmpty(q, "experiments", exposuresFlags.Experiments)
		setIfNonEmpty(q, "gates", exposuresFlags.Gates)
		setIfNonEmpty(q, "configs", exposuresFlags.Configs)
		return fetchOne("exposures", "/console/v1/exposure_count", q, map[string]interface{}{
			"experiments": exposuresFlags.Experiments,
			"gates":       exposuresFlags.Gates,
			"configs":     exposuresFlags.Configs,
		})
	},
}

func init() {
	f := exposuresCmd.Flags()
	f.StringVar(&exposuresFlags.Experiments, "experiments", "", "filter to experiment exposures")
	f.StringVar(&exposuresFlags.Gates, "gates", "", "filter to gate exposures")
	f.StringVar(&exposuresFlags.Configs, "configs", "", "filter to dynamic config exposures")
	rootCmd.AddCommand(exposuresCmd)
}
