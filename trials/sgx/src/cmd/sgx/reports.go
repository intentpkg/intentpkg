package main

import (
	"fmt"
	"net/url"
	"os"

	"github.com/spf13/cobra"
)

type reportsFlagsT struct {
	Type string
	Date string
}

var reportsFlags reportsFlagsT

// validReportTypes is the set of report types the api accepts.
var validReportTypes = map[string]bool{
	"first_exposures":      true,
	"pulse_daily":          true,
	"topline_impact_daily": true,
}

var reportsCmd = &cobra.Command{
	Use:           "reports",
	Short:         "request a bulk report download url (depth-1 top-level)",
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		// Both flags are marked required by cobra; this is a belt-and-braces
		// check that also validates the type value before any api call.
		if reportsFlags.Type == "" || reportsFlags.Date == "" {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"reports", fmt.Errorf("--type and --date are both required"), effectiveFormat())
			return errSeeEnvelope()
		}
		if !validReportTypes[reportsFlags.Type] {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"reports",
				fmt.Errorf("invalid --type %q (allowed: first_exposures, pulse_daily, topline_impact_daily)",
					reportsFlags.Type),
				effectiveFormat())
			return errSeeEnvelope()
		}
		q := url.Values{}
		q.Set("type", reportsFlags.Type)
		q.Set("date", reportsFlags.Date)
		return fetchOne("reports", "/console/v1/reports", q, map[string]interface{}{
			"type": reportsFlags.Type,
			"date": reportsFlags.Date,
		})
	},
}

func init() {
	f := reportsCmd.Flags()
	f.StringVar(&reportsFlags.Type, "type", "",
		"required: first_exposures | pulse_daily | topline_impact_daily")
	f.StringVar(&reportsFlags.Date, "date", "", "required: YYYY-MM-DD")
	_ = reportsCmd.MarkFlagRequired("type")
	_ = reportsCmd.MarkFlagRequired("date")
	rootCmd.AddCommand(reportsCmd)
}
