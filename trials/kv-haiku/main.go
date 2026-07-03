package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	ExitSuccess    = 0
	ExitAborted    = 1
	ExitUsageError = 2
	ExitNotFound   = 4
)

var (
	storeFlag = flag.String("store", "", "path to the JSON store file")
	yesFlag   = flag.Bool("yes", false, "skip confirmation prompt for delete")
)

func main() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: kv [--store PATH] COMMAND [ARGS]\n")
	}

	// Parse flags, but allow flags to appear anywhere in the argument list
	flag.Parse()
	args := flag.Args()

	if len(args) == 0 {
		fmt.Fprintf(os.Stderr, "error: no command provided\n")
		os.Exit(ExitUsageError)
	}

	cmd := args[0]
	cmdArgs := args[1:]

	storePath := resolveStorePath(*storeFlag)

	switch cmd {
	case "version":
		if len(cmdArgs) != 0 {
			fmt.Fprintf(os.Stderr, "error: version takes no arguments\n")
			os.Exit(ExitUsageError)
		}
		cmdVersion()

	case "set":
		if len(cmdArgs) != 2 {
			fmt.Fprintf(os.Stderr, "error: set requires exactly 2 arguments (key, value)\n")
			os.Exit(ExitUsageError)
		}
		cmdSet(storePath, cmdArgs[0], cmdArgs[1])

	case "get":
		if len(cmdArgs) != 1 {
			fmt.Fprintf(os.Stderr, "error: get requires exactly 1 argument (key)\n")
			os.Exit(ExitUsageError)
		}
		cmdGet(storePath, cmdArgs[0])

	case "list":
		if len(cmdArgs) != 0 {
			fmt.Fprintf(os.Stderr, "error: list takes no arguments\n")
			os.Exit(ExitUsageError)
		}
		cmdList(storePath)

	case "delete":
		// For delete, we need to handle the key and the --yes flag
		// The key must be present; --yes may appear before or after
		key, yes := parseDeleteArgs(cmdArgs)
		if key == "" {
			fmt.Fprintf(os.Stderr, "error: delete requires exactly 1 argument (key)\n")
			os.Exit(ExitUsageError)
		}
		cmdDelete(storePath, key, yes)

	default:
		fmt.Fprintf(os.Stderr, "error: unknown command %q\n", cmd)
		os.Exit(ExitUsageError)
	}
}

func parseDeleteArgs(args []string) (string, bool) {
	var key string
	yes := false

	for _, arg := range args {
		if arg == "--yes" {
			yes = true
		} else if key == "" {
			key = arg
		}
	}

	return key, yes
}

func resolveStorePath(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	if envValue := os.Getenv("KV_STORE"); envValue != "" {
		return envValue
	}
	return "./kv-store.json"
}

func loadStore(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return make(map[string]string), nil
		}
		return nil, err
	}

	if len(data) == 0 {
		return make(map[string]string), nil
	}

	store := make(map[string]string)
	if err := json.Unmarshal(data, &store); err != nil {
		return nil, err
	}
	return store, nil
}

func saveStore(path string, store map[string]string) error {
	data, err := json.Marshal(store)
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)
	if dir == "" {
		dir = "."
	}

	tmpFile, err := os.CreateTemp(dir, ".kv-tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()

	_, err = tmpFile.Write(data)
	if err != nil {
		tmpFile.Close()
		os.Remove(tmpPath)
		return err
	}
	tmpFile.Close()

	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return err
	}

	return nil
}

func cmdVersion() {
	output := map[string]string{
		"name":    "kv",
		"version": "0.1.0",
	}
	data, _ := json.Marshal(output)
	fmt.Fprintln(os.Stdout, string(data))
	os.Exit(ExitSuccess)
}

func cmdSet(storePath, key, value string) {
	store, err := loadStore(storePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: failed to load store: %v\n", err)
		os.Exit(ExitUsageError)
	}

	store[key] = value

	if err := saveStore(storePath, store); err != nil {
		fmt.Fprintf(os.Stderr, "error: failed to save store: %v\n", err)
		os.Exit(ExitUsageError)
	}

	os.Exit(ExitSuccess)
}

func cmdGet(storePath, key string) {
	store, err := loadStore(storePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: failed to load store: %v\n", err)
		os.Exit(ExitUsageError)
	}

	value, exists := store[key]
	if !exists {
		fmt.Fprintf(os.Stderr, "error: key not found: %q\n", key)
		os.Exit(ExitNotFound)
	}

	fmt.Fprintln(os.Stdout, value)
	os.Exit(ExitSuccess)
}

func cmdList(storePath string) {
	store, err := loadStore(storePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: failed to load store: %v\n", err)
		os.Exit(ExitUsageError)
	}

	data, _ := json.Marshal(store)
	fmt.Fprintln(os.Stdout, string(data))
	os.Exit(ExitSuccess)
}

func cmdDelete(storePath, key string, skipPrompt bool) {
	if !skipPrompt {
		fmt.Fprintf(os.Stderr, "delete %q? [y/N] ", key)
		response, err := readLine(os.Stdin)
		if err != nil && err != io.EOF {
			fmt.Fprintf(os.Stderr, "error: failed to read input: %v\n", err)
			os.Exit(ExitUsageError)
		}

		response = strings.TrimSpace(strings.ToLower(response))
		if response != "y" && response != "yes" {
			os.Exit(ExitAborted)
		}
	}

	store, err := loadStore(storePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: failed to load store: %v\n", err)
		os.Exit(ExitUsageError)
	}

	_, exists := store[key]
	if !exists {
		fmt.Fprintf(os.Stderr, "error: key not found: %q\n", key)
		os.Exit(ExitNotFound)
	}

	delete(store, key)

	if err := saveStore(storePath, store); err != nil {
		fmt.Fprintf(os.Stderr, "error: failed to save store: %v\n", err)
		os.Exit(ExitUsageError)
	}

	os.Exit(ExitSuccess)
}

func readLine(r io.Reader) (string, error) {
	var line []byte
	for {
		b := make([]byte, 1)
		n, err := r.Read(b)
		if err != nil {
			if err == io.EOF && len(line) > 0 {
				return string(line), nil
			}
			return string(line), err
		}
		if n == 0 {
			continue
		}
		if b[0] == '\n' {
			return string(line), nil
		}
		line = append(line, b[0])
	}
}
