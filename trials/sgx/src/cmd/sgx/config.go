package main

import (
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/spf13/cobra"

	"example.com/sgx/internal/config"
	"example.com/sgx/internal/output"
)

// configCmd is the parent for the 5 config subcommands.
var configCmd = &cobra.Command{
	Use:           "config",
	Short:         "manage api keys and per-project settings",
	SilenceErrors: true,
	SilenceUsage:  true,
}

// configAddFlags is the per-invocation bag for the `config add` flags.
type configAddFlags struct {
	APIKey  string
	BaseURL string
	Format  string
}

var configAdd configAddFlags

var configAddCmd = &cobra.Command{
	Use:           "add <name>",
	Short:         "add or update a project entry",
	Args:          cobra.ExactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]
		if configAdd.APIKey == "" {
			return errors.New("--api-key is required")
		}
		if configAdd.Format != "" && !output.ValidFormat(configAdd.Format) {
			return fmt.Errorf("invalid --format %q (allowed: json, table, compact)", configAdd.Format)
		}
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		if cfg.Projects == nil {
			cfg.Projects = map[string]config.Project{}
		}
		cfg.Projects[name] = config.Project{
			APIKey:  configAdd.APIKey,
			BaseURL: configAdd.BaseURL,
			Format:  configAdd.Format,
		}
		if cfg.DefaultProject == "" {
			cfg.DefaultProject = name
		}
		if err := config.Save(cfg); err != nil {
			return err
		}
		data := map[string]interface{}{
			"name":             name,
			"is_default":       cfg.DefaultProject == name,
			"api_key_masked":   config.MaskAPIKey(configAdd.APIKey),
			"base_url":         configAdd.BaseURL,
			"format":           configAdd.Format,
			"config_file_path": config.Path(),
		}
		return output.EmitSuccess(os.Stdout, "config.add",
			map[string]interface{}{"name": name},
			data, nil, effectiveFormat())
	},
}

var configRemoveCmd = &cobra.Command{
	Use:           "remove <name>",
	Short:         "remove a project entry",
	Args:          cobra.ExactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		if _, ok := cfg.Projects[name]; !ok {
			return fmt.Errorf("project %q does not exist", name)
		}
		delete(cfg.Projects, name)
		// If we removed the default, pick an arbitrary remaining
		// project, or clear the field if none remain.
		if cfg.DefaultProject == name {
			cfg.DefaultProject = ""
			for n := range cfg.Projects {
				cfg.DefaultProject = n
				break
			}
		}
		if err := config.Save(cfg); err != nil {
			return err
		}
		data := map[string]interface{}{
			"removed":             name,
			"new_default_project": cfg.DefaultProject,
		}
		return output.EmitSuccess(os.Stdout, "config.remove",
			map[string]interface{}{"name": name},
			data, nil, effectiveFormat())
	},
}

var configListCmd = &cobra.Command{
	Use:           "list",
	Short:         "list configured projects (api keys masked)",
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		// Legacy flat shape: emit a single "(legacy)" row.
		if cfg.IsLegacy() {
			rows := []map[string]interface{}{
				{
					"name":           "(legacy)",
					"is_default":     true,
					"api_key_masked": config.MaskAPIKey(cfg.APIKey),
				},
			}
			return output.EmitSuccess(os.Stdout, "config.list", nil, rows, nil, effectiveFormat())
		}
		// Modern shape: sort names for stable output.
		names := make([]string, 0, len(cfg.Projects))
		for n := range cfg.Projects {
			names = append(names, n)
		}
		sort.Strings(names)
		rows := make([]map[string]interface{}, 0, len(names))
		for _, n := range names {
			p := cfg.Projects[n]
			rows = append(rows, map[string]interface{}{
				"name":           n,
				"is_default":     n == cfg.DefaultProject,
				"api_key_masked": config.MaskAPIKey(p.APIKey),
				"base_url":       p.BaseURL,
				"format":         p.Format,
			})
		}
		return output.EmitSuccess(os.Stdout, "config.list", nil, rows, nil, effectiveFormat())
	},
}

var configUseCmd = &cobra.Command{
	Use:           "use <name>",
	Short:         "set the default project",
	Args:          cobra.ExactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		if _, ok := cfg.Projects[name]; !ok {
			return fmt.Errorf("project %q does not exist", name)
		}
		cfg.DefaultProject = name
		if err := config.Save(cfg); err != nil {
			return err
		}
		return output.EmitSuccess(os.Stdout, "config.use",
			map[string]interface{}{"name": name},
			map[string]interface{}{"default_project": name},
			nil, effectiveFormat())
	},
}

var configCurrentCmd = &cobra.Command{
	Use:           "current",
	Short:         "show the resolved active project",
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		res := config.Resolve(cfg, flags.APIKey, flags.BaseURL, flags.Format, flags.Project)
		if res.APIKey == "" && res.ProjectName == "" {
			return errors.New("no project configured — run `sgx config add` first")
		}
		data := map[string]interface{}{
			"project":         res.ProjectName,
			"project_source":  res.ProjectSrc,
			"api_key_masked":  config.MaskAPIKey(res.APIKey),
			"api_key_source":  res.APIKeySrc,
			"base_url":        res.BaseURL,
			"base_url_source": res.BaseURLSrc,
			"format":          res.Format,
			"format_source":   res.FormatSrc,
		}
		return output.EmitSuccess(os.Stdout, "config.current", nil, data, nil, effectiveFormat())
	},
}

func init() {
	configAddCmd.Flags().StringVar(&configAdd.APIKey, "api-key", "", "statsig api key (required)")
	configAddCmd.Flags().StringVar(&configAdd.BaseURL, "base-url", "", "per-project base url override")
	configAddCmd.Flags().StringVar(&configAdd.Format, "format", "", "per-project output format override")
	_ = configAddCmd.MarkFlagRequired("api-key")

	configCmd.AddCommand(configAddCmd, configRemoveCmd, configListCmd, configUseCmd, configCurrentCmd)
	rootCmd.AddCommand(configCmd)
}
