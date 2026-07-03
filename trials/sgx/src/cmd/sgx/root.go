package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"example.com/sgx/internal/output"
)

// globalFlags is a value-type bag for the persistent flags on rootCmd.
// Subcommands read from this directly; they all live in package main so
// no exported accessor is needed.
type globalFlags struct {
	APIKey     string
	Project    string
	BaseURL    string
	Format     string
	Verbose    bool
	NoPaginate bool
	Page       int
	Limit      int
}

var flags globalFlags

// rootCmd is the top-level `sgx` command. Subcommand files (config.go,
// experiments.go, version.go, …) attach themselves via init().
var rootCmd = &cobra.Command{
	Use:   "sgx",
	Short: "readonly cli for the statsig console api",
	Long: `sgx is a read-only command-line client for the Statsig console API.
Every command issues an HTTP GET; output is a JSON envelope on stdout
with human diagnostics on stderr.`,
	SilenceErrors: true,
	SilenceUsage:  true,
	// Persistent pre-run: validate --format. Cobra exits with its own
	// code on a returned error from a PersistentPreRunE; we want exit 3
	// for an undeclared format (sgx-functional-090), and that is exactly
	// what cobra returns for these arg-validation failures when the
	// process is wired to use cobra.Execute's return.
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		if flags.Format != "" && !output.ValidFormat(flags.Format) {
			return fmt.Errorf("invalid --format %q (allowed: json, table, compact)", flags.Format)
		}
		return nil
	},
}

func init() {
	pf := rootCmd.PersistentFlags()
	pf.StringVar(&flags.APIKey, "api-key", "", "statsig api key (overrides env and config)")
	pf.StringVar(&flags.Project, "project", "", "active project name (overrides default_project)")
	pf.StringVar(&flags.BaseURL, "base-url", "", "statsig api base url override")
	pf.StringVar(&flags.Format, "format", "", "output format: json (default), compact, table")
	pf.BoolVar(&flags.Verbose, "verbose", false, "trace requests/responses on stderr")
	pf.BoolVar(&flags.NoPaginate, "no-paginate", false, "disable auto-pagination (single GET only)")
	pf.IntVar(&flags.Page, "page", 0, "request a specific page (disables auto-pagination)")
	pf.IntVar(&flags.Limit, "limit", 0, "per-page limit (default 100, max 100)")
}

// Execute runs the cobra root command. Returns the exit code the
// process should terminate with. Cobra arg-parse failures and unknown
// commands map to exit 3 per sgx's exit_codes table.
func Execute() int {
	err := rootCmd.Execute()
	if err == nil {
		return 0
	}
	// At this point any RunE that wanted a non-cobra exit code has
	// already routed through emitCommandError and the process exit code
	// is recorded in a package-level slot for retrieval. In that case the
	// human Error/Hint lines were already written to stderr by the RunE.
	if exitOverride != 0 {
		return exitOverride
	}
	// Otherwise this is a cobra-level failure: an unknown command, an
	// unknown / missing-required flag, or a positional-arg-count
	// violation. Every command sets SilenceErrors:true (so the JSON
	// envelope stays the only stdout output), which means cobra did NOT
	// print the diagnostic itself. We print it to stderr here — the
	// required-args / unknown-flag / unknown-command intents all assert a
	// non-empty stderr message — and map to exit 3 per spec.
	fmt.Fprintf(os.Stderr, "Error: %s\n", err)
	return 3
}

// exitOverride lets a RunE communicate the process-level exit code
// without leaking it into cobra's own usage / error reporting.
// Subcommand handlers set this after emitting their envelope.
var exitOverride int
