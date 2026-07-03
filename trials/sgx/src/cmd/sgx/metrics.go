package main

import (
	"net/url"

	"github.com/spf13/cobra"
)

var metricsCmd = &cobra.Command{
	Use:           "metrics",
	Short:         "inspect statsig metrics",
	SilenceErrors: true,
	SilenceUsage:  true,
}

type metricsListFlagsT struct {
	Tags       string
	ShowHidden bool
}

var metricsListFlags metricsListFlagsT

var metricsListCmd = &cobra.Command{
	Use:           "list",
	Short:         "list metrics (paginated)",
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		q := url.Values{}
		setIfNonEmpty(q, "tags", metricsListFlags.Tags)
		if metricsListFlags.ShowHidden {
			q.Set("showHidden", "true")
		}
		return fetchList("metrics.list", "/console/v1/metrics/list", q, nil)
	},
}

var metricsGetCmd = &cobra.Command{
	Use:           "get <id>",
	Short:         "fetch a single metric (id format: <name>::<type>)",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		// `::` is passed through literally — NOT url-encoded (see spec
		// "colon-bearing metric ids"). The client takes path verbatim.
		return fetchOne("metrics.get", "/console/v1/metrics/"+id, nil,
			map[string]interface{}{"id": id})
	},
}

type metricsValueFlagsT struct {
	Date string
}

var metricsValueFlags metricsValueFlagsT

var metricsValueCmd = &cobra.Command{
	Use:           "value <id>",
	Short:         "fetch the value of a single metric (id passed as ?id=)",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		// DIVERGENT: id goes as a query param against the base path, NOT a
		// path segment.
		q := url.Values{}
		q.Set("id", id)
		setIfNonEmpty(q, "date", metricsValueFlags.Date)
		return fetchOne("metrics.value", "/console/v1/metrics", q,
			map[string]interface{}{"id": id})
	},
}

type metricsValuesFlagsT struct {
	Date string
	Name string
	Type string
}

var metricsValuesFlags metricsValuesFlagsT

var metricsValuesCmd = &cobra.Command{
	Use:           "values",
	Short:         "fetch metric values (paginated)",
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		q := url.Values{}
		setIfNonEmpty(q, "date", metricsValuesFlags.Date)
		setIfNonEmpty(q, "name", metricsValuesFlags.Name)
		setIfNonEmpty(q, "type", metricsValuesFlags.Type)
		return fetchList("metrics.values", "/console/v1/metrics/values", q, nil)
	},
}

var metricsExperimentsCmd = &cobra.Command{
	Use:           "experiments <id>",
	Short:         "fetch experiments using this metric",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		return fetchOne("metrics.experiments",
			"/console/v1/metrics/"+id+"/experiments", nil,
			map[string]interface{}{"id": id})
	},
}

var metricsSQLCmd = &cobra.Command{
	Use:           "sql <id>",
	Short:         "fetch the underlying SQL for a metric",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		return fetchOne("metrics.sql", "/console/v1/metrics/"+id+"/sql", nil,
			map[string]interface{}{"id": id})
	},
}

var metricsSourcesCmd = &cobra.Command{
	Use:           "sources",
	Short:         "list metric sources",
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		return fetchOne("metrics.sources", "/console/v1/metrics/metric_source/list", nil, nil)
	},
}

func init() {
	lf := metricsListCmd.Flags()
	lf.StringVar(&metricsListFlags.Tags, "tags", "", "filter by tags")
	lf.BoolVar(&metricsListFlags.ShowHidden, "show-hidden", false, "show hidden metrics")

	vf := metricsValueCmd.Flags()
	vf.StringVar(&metricsValueFlags.Date, "date", "", "date YYYY-MM-DD")

	vsf := metricsValuesCmd.Flags()
	vsf.StringVar(&metricsValuesFlags.Date, "date", "", "date YYYY-MM-DD")
	vsf.StringVar(&metricsValuesFlags.Name, "name", "", "filter by name")
	vsf.StringVar(&metricsValuesFlags.Type, "type", "", "filter by type")

	metricsCmd.AddCommand(
		metricsListCmd,
		metricsGetCmd,
		metricsValueCmd,
		metricsValuesCmd,
		metricsExperimentsCmd,
		metricsSQLCmd,
		metricsSourcesCmd,
	)
	rootCmd.AddCommand(metricsCmd)
}
