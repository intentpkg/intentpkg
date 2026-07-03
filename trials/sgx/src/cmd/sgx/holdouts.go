package main

import (
	"net/url"
	"strconv"

	"github.com/spf13/cobra"
)

var holdoutsCmd = &cobra.Command{
	Use:           "holdouts",
	Short:         "inspect statsig holdouts",
	SilenceErrors: true,
	SilenceUsage:  true,
}

var holdoutsListCmd = &cobra.Command{
	Use:           "list",
	Short:         "list holdouts (single page)",
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		// holdouts list is single-GET only — no auto-pagination.
		return fetchOne("holdouts.list", "/console/v1/holdouts", nil, nil)
	},
}

var holdoutsGetCmd = &cobra.Command{
	Use:           "get <id>",
	Short:         "fetch a single holdout",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		return fetchOne("holdouts.get", "/console/v1/holdouts/"+id, nil,
			map[string]interface{}{"id": id})
	},
}

type holdoutsPulseFlagsT struct {
	NoCuped    bool
	Confidence int
}

var holdoutsPulseFlags holdoutsPulseFlagsT

var holdoutsPulseCmd = &cobra.Command{
	Use:           "pulse <id>",
	Short:         "fetch holdout pulse results",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		q := url.Values{}
		q.Set("cuped", strconv.FormatBool(!holdoutsPulseFlags.NoCuped))
		if holdoutsPulseFlags.Confidence != 0 {
			q.Set("confidenceIntervalLevel", strconv.Itoa(holdoutsPulseFlags.Confidence))
		}
		return fetchOne("holdouts.pulse", "/console/v1/holdouts/"+id+"/pulse_results", q,
			map[string]interface{}{"id": id})
	},
}

func init() {
	pf := holdoutsPulseCmd.Flags()
	pf.BoolVar(&holdoutsPulseFlags.NoCuped, "no-cuped", false, "disable CUPED adjustment")
	pf.IntVar(&holdoutsPulseFlags.Confidence, "confidence", 95, "confidence interval percentage")

	holdoutsCmd.AddCommand(holdoutsListCmd, holdoutsGetCmd, holdoutsPulseCmd)
	rootCmd.AddCommand(holdoutsCmd)
}
