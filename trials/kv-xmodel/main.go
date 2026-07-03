package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

const version = "0.1.0"

func main() {
	args := os.Args[1:]

	// Parse top-level --store flag before dispatching to subcommands.
	// The flag may appear anywhere before the subcommand name.
	storePath, args := extractStoreFlag(args)
	if storePath == "" {
		storePath = resolveStorePath()
	}

	if len(args) == 0 {
		fprintfStderr("usage: kv [--store <path>] <command> [args]\n")
		fprintfStderr("commands: version set get list delete\n")
		os.Exit(2)
	}

	cmd := args[0]
	rest := args[1:]

	switch cmd {
	case "version":
		cmdVersion(rest)
	case "set":
		cmdSet(rest, storePath)
	case "get":
		cmdGet(rest, storePath)
	case "list":
		cmdList(rest, storePath)
	case "delete":
		cmdDelete(rest, storePath)
	default:
		fprintfStderr("unknown command: %q\n", cmd)
		os.Exit(2)
	}
}

// extractStoreFlag scans args for --store <value> or --store=<value>
// and returns the value and the remaining args (with the flag removed).
func extractStoreFlag(args []string) (string, []string) {
	var store string
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--store" {
			if i+1 < len(args) {
				store = args[i+1]
				i++
			} else {
				fprintfStderr("--store requires an argument\n")
				os.Exit(2)
			}
		} else if strings.HasPrefix(a, "--store=") {
			store = strings.TrimPrefix(a, "--store=")
		} else {
			out = append(out, a)
		}
	}
	return store, out
}

func resolveStorePath() string {
	if v := os.Getenv("KV_STORE"); v != "" {
		return v
	}
	return "./kv-store.json"
}

// ---------- commands ----------

func cmdVersion(args []string) {
	if len(args) != 0 {
		fprintfStderr("version: unexpected arguments\n")
		os.Exit(2)
	}
	obj := map[string]string{"name": "kv", "version": version}
	writeJSON(obj)
	os.Exit(0)
}

func cmdSet(args []string, storePath string) {
	if len(args) != 2 {
		fprintfStderr("set: requires exactly two arguments: key value\n")
		os.Exit(2)
	}
	key, val := args[0], args[1]

	store := loadStore(storePath)
	store[key] = val
	saveStore(storePath, store)
	os.Exit(0)
}

func cmdGet(args []string, storePath string) {
	if len(args) != 1 {
		fprintfStderr("get: requires exactly one argument: key\n")
		os.Exit(2)
	}
	key := args[0]

	store := loadStore(storePath)
	val, ok := store[key]
	if !ok {
		fprintfStderr("key not found: %q\n", key)
		os.Exit(4)
	}
	fmt.Println(val)
	os.Exit(0)
}

func cmdList(args []string, storePath string) {
	if len(args) != 0 {
		fprintfStderr("list: unexpected arguments\n")
		os.Exit(2)
	}
	store := loadStore(storePath)
	writeJSON(store)
	os.Exit(0)
}

func cmdDelete(args []string, storePath string) {
	// Parse --yes flag out of args.
	yes := false
	var rest []string
	for _, a := range args {
		if a == "--yes" {
			yes = true
		} else if strings.HasPrefix(a, "-") {
			fprintfStderr("delete: unknown flag: %q\n", a)
			os.Exit(2)
		} else {
			rest = append(rest, a)
		}
	}

	if len(rest) != 1 {
		fprintfStderr("delete: requires exactly one argument: key\n")
		os.Exit(2)
	}
	key := rest[0]

	if !yes {
		// Prompt on stderr, read from stdin.
		fmt.Fprintf(os.Stderr, "Delete key %q? [y/N] ", key)
		scanner := bufio.NewScanner(os.Stdin)
		scanner.Scan()
		answer := strings.TrimSpace(strings.ToLower(scanner.Text()))
		if answer != "y" && answer != "yes" {
			fprintfStderr("aborted\n")
			os.Exit(1)
		}
	}

	// Confirmation passed (or bypassed). Now check existence.
	store := loadStore(storePath)
	if _, ok := store[key]; !ok {
		fprintfStderr("key not found: %q\n", key)
		os.Exit(4)
	}
	delete(store, key)
	saveStore(storePath, store)
	os.Exit(0)
}

// ---------- store I/O ----------

func loadStore(path string) map[string]string {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return make(map[string]string)
		}
		fprintfStderr("failed to read store: %v\n", err)
		os.Exit(2)
	}
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		fprintfStderr("failed to parse store: %v\n", err)
		os.Exit(2)
	}
	return m
}

func saveStore(path string, store map[string]string) {
	data, err := json.Marshal(store)
	if err != nil {
		fprintfStderr("failed to marshal store: %v\n", err)
		os.Exit(2)
	}

	// Atomic write: write to a temp file in the same directory, then rename.
	dir := dirOf(path)
	tmp, err := os.CreateTemp(dir, ".kv-store-*.json.tmp")
	if err != nil {
		fprintfStderr("failed to create temp file: %v\n", err)
		os.Exit(2)
	}
	tmpName := tmp.Name()

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		fprintfStderr("failed to write temp file: %v\n", err)
		os.Exit(2)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		fprintfStderr("failed to close temp file: %v\n", err)
		os.Exit(2)
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		fprintfStderr("failed to rename temp file: %v\n", err)
		os.Exit(2)
	}
}

func dirOf(path string) string {
	// Find last slash.
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' || path[i] == os.PathSeparator {
			return path[:i]
		}
	}
	return "."
}

// ---------- helpers ----------

func writeJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	if err := enc.Encode(v); err != nil {
		fprintfStderr("failed to encode JSON: %v\n", err)
		os.Exit(2)
	}
}

func fprintfStderr(format string, a ...any) {
	fmt.Fprintf(os.Stderr, format, a...)
}
