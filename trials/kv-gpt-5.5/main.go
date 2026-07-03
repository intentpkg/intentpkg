package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	appName          = "kv"
	appVersion       = "v0.0.0"
	defaultStorePath = "./kv-store.json"

	exitSuccess  = 0
	exitAborted  = 1
	exitUsage    = 2
	exitNotFound = 4
)

type config struct {
	storePath string
	output    string
}

type commandFlags struct {
	yes bool
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Getenv))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string) int {
	cfg := config{output: "json"}

	cmd, rest, help, err := parsePreCommandFlags(args, &cfg)
	if err != nil {
		return usageError(stderr, err.Error())
	}
	if help {
		printRootHelp(stdout)
		return exitSuccess
	}
	if cmd == "" {
		return usageError(stderr, "missing command")
	}
	if cmd == "help" {
		if len(rest) != 0 {
			return usageError(stderr, "unexpected argument: "+rest[0])
		}
		printRootHelp(stdout)
		return exitSuccess
	}
	if !isKnownCommand(cmd) {
		fmt.Fprintf(stderr, "error: unknown command: %s\n", cmd)
		fmt.Fprintln(stderr, "valid commands: version, set, get, list, delete")
		return exitUsage
	}

	positionals, flags, commandHelp, err := parseCommandFlags(cmd, rest, &cfg)
	if err != nil {
		return usageError(stderr, err.Error())
	}
	if commandHelp {
		printCommandHelp(stdout, cmd)
		return exitSuccess
	}

	if err := validateArity(cmd, positionals); err != nil {
		return usageError(stderr, err.Error())
	}

	storePath, err := resolveStorePath(cfg, getenv)
	if err != nil {
		return usageError(stderr, err.Error())
	}

	switch cmd {
	case "version":
		return handleVersion(stdout)
	case "set":
		return handleSet(stderr, storePath, positionals[0], positionals[1])
	case "get":
		return handleGet(stdout, stderr, storePath, positionals[0])
	case "list":
		return handleList(stdout, stderr, storePath)
	case "delete":
		return handleDelete(stdin, stderr, storePath, positionals[0], flags.yes)
	default:
		return usageError(stderr, "unknown command: "+cmd)
	}
}

func parsePreCommandFlags(args []string, cfg *config) (cmd string, rest []string, help bool, err error) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			if i+1 >= len(args) {
				return "", nil, false, errors.New("missing command")
			}
			return args[i+1], args[i+2:], false, nil
		case arg == "--help" || arg == "-h":
			return "", nil, true, nil
		case arg == "--store":
			if i+1 >= len(args) {
				return "", nil, false, errors.New("missing value for --store")
			}
			i++
			if err := setStorePath(cfg, args[i]); err != nil {
				return "", nil, false, err
			}
		case strings.HasPrefix(arg, "--store="):
			if err := setStorePath(cfg, strings.TrimPrefix(arg, "--store=")); err != nil {
				return "", nil, false, err
			}
		case arg == "--output":
			if i+1 >= len(args) {
				return "", nil, false, errors.New("missing value for --output")
			}
			i++
			if err := setOutput(cfg, args[i]); err != nil {
				return "", nil, false, err
			}
		case strings.HasPrefix(arg, "--output="):
			if err := setOutput(cfg, strings.TrimPrefix(arg, "--output=")); err != nil {
				return "", nil, false, err
			}
		case strings.HasPrefix(arg, "-"):
			return "", nil, false, fmt.Errorf("unknown flag: %s", arg)
		default:
			return arg, args[i+1:], false, nil
		}
	}
	return "", nil, false, nil
}

func parseCommandFlags(cmd string, args []string, cfg *config) ([]string, commandFlags, bool, error) {
	var positionals []string
	var flags commandFlags
	afterDash := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if afterDash {
			positionals = append(positionals, arg)
			continue
		}

		switch {
		case arg == "--":
			afterDash = true
		case arg == "--help" || arg == "-h":
			return nil, flags, true, nil
		case arg == "--store":
			if i+1 >= len(args) {
				return nil, flags, false, errors.New("missing value for --store")
			}
			i++
			if err := setStorePath(cfg, args[i]); err != nil {
				return nil, flags, false, err
			}
		case strings.HasPrefix(arg, "--store="):
			if err := setStorePath(cfg, strings.TrimPrefix(arg, "--store=")); err != nil {
				return nil, flags, false, err
			}
		case arg == "--output":
			if i+1 >= len(args) {
				return nil, flags, false, errors.New("missing value for --output")
			}
			i++
			if err := setOutput(cfg, args[i]); err != nil {
				return nil, flags, false, err
			}
		case strings.HasPrefix(arg, "--output="):
			if err := setOutput(cfg, strings.TrimPrefix(arg, "--output=")); err != nil {
				return nil, flags, false, err
			}
		case cmd == "delete" && arg == "--yes":
			flags.yes = true
		case strings.HasPrefix(arg, "-"):
			return nil, flags, false, fmt.Errorf("unknown flag: %s", arg)
		default:
			positionals = append(positionals, arg)
		}
	}

	return positionals, flags, false, nil
}

func setStorePath(cfg *config, value string) error {
	if value == "" {
		return errors.New("store path is empty")
	}
	cfg.storePath = value
	return nil
}

func setOutput(cfg *config, value string) error {
	if value == "" {
		return errors.New("output format is empty")
	}
	if value != "json" {
		return fmt.Errorf("unknown output format: %s", value)
	}
	cfg.output = value
	return nil
}

func isKnownCommand(cmd string) bool {
	switch cmd {
	case "version", "set", "get", "list", "delete":
		return true
	default:
		return false
	}
}

func validateArity(cmd string, args []string) error {
	switch cmd {
	case "version", "list":
		if len(args) > 0 {
			return fmt.Errorf("unexpected argument: %s", args[0])
		}
	case "set":
		if len(args) < 1 {
			return errors.New("missing required argument: key")
		}
		if len(args) < 2 {
			return errors.New("missing required argument: value")
		}
		if len(args) > 2 {
			return fmt.Errorf("unexpected argument: %s", args[2])
		}
	case "get", "delete":
		if len(args) < 1 {
			return errors.New("missing required argument: key")
		}
		if len(args) > 1 {
			return fmt.Errorf("unexpected argument: %s", args[1])
		}
	}
	return nil
}

func resolveStorePath(cfg config, getenv func(string) string) (string, error) {
	path := cfg.storePath
	if path == "" {
		path = getenv("KV_STORE")
	}
	if path == "" {
		path = defaultStorePath
	}
	if path == "" {
		return "", errors.New("store path is empty")
	}

	dir := filepath.Dir(path)
	if dir == "" {
		dir = "."
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("store path is not resolvable: %v", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("store path parent is not a directory: %s", dir)
	}
	return path, nil
}

func handleVersion(stdout io.Writer) int {
	out := struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}{
		Name:    appName,
		Version: appVersion,
	}
	writeJSONLine(stdout, out)
	return exitSuccess
}

func handleSet(stderr io.Writer, storePath, key, value string) int {
	store, err := loadStore(storePath)
	if err != nil {
		return storeError(stderr, err)
	}
	store[key] = value
	if err := saveStore(storePath, store); err != nil {
		return storeError(stderr, err)
	}
	return exitSuccess
}

func handleGet(stdout, stderr io.Writer, storePath, key string) int {
	store, err := loadStore(storePath)
	if err != nil {
		return storeError(stderr, err)
	}
	value, ok := store[key]
	if !ok {
		return notFound(stderr, key)
	}
	fmt.Fprintln(stdout, value)
	return exitSuccess
}

func handleList(stdout, stderr io.Writer, storePath string) int {
	store, err := loadStore(storePath)
	if err != nil {
		return storeError(stderr, err)
	}
	writeJSONLine(stdout, store)
	return exitSuccess
}

func handleDelete(stdin io.Reader, stderr io.Writer, storePath, key string, yes bool) int {
	if !yes {
		fmt.Fprintf(stderr, "confirm delete %q? [y/N]: ", key)
		confirmed, err := readConfirmation(stdin)
		if err != nil {
			fmt.Fprintln(stderr)
			fmt.Fprintf(stderr, "error: reading confirmation: %v\n", err)
			return exitAborted
		}
		if !confirmed {
			fmt.Fprintln(stderr, "aborted")
			return exitAborted
		}
		fmt.Fprintln(stderr)
	}

	store, err := loadStore(storePath)
	if err != nil {
		return storeError(stderr, err)
	}
	if _, ok := store[key]; !ok {
		return notFound(stderr, key)
	}
	delete(store, key)
	if err := saveStore(storePath, store); err != nil {
		return storeError(stderr, err)
	}
	return exitSuccess
}

func readConfirmation(stdin io.Reader) (bool, error) {
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	answer := strings.TrimSpace(line)
	return answer == "y" || answer == "yes", nil
}

func loadStore(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]string{}, nil
		}
		return nil, fmt.Errorf("load store: %w", err)
	}

	var store map[string]string
	if err := json.Unmarshal(data, &store); err != nil {
		return nil, fmt.Errorf("invalid store JSON: %w", err)
	}
	if store == nil {
		return nil, errors.New("invalid store JSON: expected object")
	}
	return store, nil
}

func saveStore(path string, store map[string]string) error {
	dir := filepath.Dir(path)
	if dir == "" {
		dir = "."
	}

	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-")
	if err != nil {
		return fmt.Errorf("create temp store: %w", err)
	}

	tmpName := tmp.Name()
	closed := false
	keepTemp := false
	defer func() {
		if !closed {
			_ = tmp.Close()
		}
		if !keepTemp {
			_ = os.Remove(tmpName)
		}
	}()

	data, err := json.Marshal(store)
	if err != nil {
		return fmt.Errorf("encode store: %w", err)
	}
	data = append(data, '\n')

	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("write temp store: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("sync temp store: %w", err)
	}
	if err := tmp.Close(); err != nil {
		closed = true
		return fmt.Errorf("close temp store: %w", err)
	}
	closed = true

	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace store: %w", err)
	}
	keepTemp = true

	if dirFile, err := os.Open(dir); err == nil {
		_ = dirFile.Sync()
		_ = dirFile.Close()
	}

	return nil
}

func writeJSONLine(stdout io.Writer, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	fmt.Fprintln(stdout, string(data))
}

func usageError(stderr io.Writer, msg string) int {
	fmt.Fprintf(stderr, "error: %s\n", msg)
	return exitUsage
}

func storeError(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "error: %v\n", err)
	return exitUsage
}

func notFound(stderr io.Writer, key string) int {
	fmt.Fprintf(stderr, "error: key not found: %s\n", key)
	return exitNotFound
}

func printRootHelp(stdout io.Writer) {
	fmt.Fprintln(stdout, "Usage: kv [--store PATH] [--output json] <command> [args]")
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, "Commands:")
	fmt.Fprintln(stdout, "  version")
	fmt.Fprintln(stdout, "  set <key> <value>")
	fmt.Fprintln(stdout, "  get <key>")
	fmt.Fprintln(stdout, "  list")
	fmt.Fprintln(stdout, "  delete [--yes] <key>")
}

func printCommandHelp(stdout io.Writer, cmd string) {
	switch cmd {
	case "version":
		fmt.Fprintln(stdout, "Usage: kv version")
	case "set":
		fmt.Fprintln(stdout, "Usage: kv set <key> <value>")
	case "get":
		fmt.Fprintln(stdout, "Usage: kv get <key>")
	case "list":
		fmt.Fprintln(stdout, "Usage: kv list")
	case "delete":
		fmt.Fprintln(stdout, "Usage: kv delete [--yes] <key>")
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, "Flags:")
		fmt.Fprintln(stdout, "  --yes    skip the confirmation prompt")
	}
}
