package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	programName      = "kv"
	version          = "v0.0.0"
	storeEnv         = "KV_STORE"
	defaultStorePath = "./kv-store.json"

	exitSuccess = 0
	exitAborted = 1
	exitUsage   = 2
	exitMissing = 4
)

type command struct {
	name          string
	args          []string
	storePath     string
	storeFlagUsed bool
	yes           bool
	help          bool
}

type cliError struct {
	code    int
	message string
}

func (e *cliError) Error() string {
	return e.message
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	cmd, err := parseArgs(args)
	if err != nil {
		return writeError(stderr, err)
	}

	if cmd.name == "" {
		if cmd.help {
			writeRootHelp(stdout)
			return exitSuccess
		}
		return writeError(stderr, usageError(rootUsage()))
	}

	if cmd.help {
		writeCommandHelp(stdout, cmd.name)
		return exitSuccess
	}

	storePath, err := resolveStorePath(cmd.storeFlagUsed, cmd.storePath)
	if err != nil {
		return writeError(stderr, err)
	}

	switch cmd.name {
	case "version":
		if len(cmd.args) != 0 {
			return writeError(stderr, usageError("version does not take any arguments"))
		}
		if err := writeJSON(stdout, map[string]string{
			"name":    programName,
			"version": version,
		}); err != nil {
			return writeError(stderr, operationalError("failed to write version", err))
		}
		return exitSuccess
	case "set":
		if len(cmd.args) != 2 {
			return writeError(stderr, usageError("set requires key and value"))
		}
		store, err := loadStore(storePath)
		if err != nil {
			return writeError(stderr, err)
		}
		key, value := cmd.args[0], cmd.args[1]
		if existing, ok := store[key]; ok && existing == value {
			return exitSuccess
		}
		store[key] = value
		if err := saveStore(storePath, store); err != nil {
			return writeError(stderr, err)
		}
		return exitSuccess
	case "get":
		if len(cmd.args) != 1 {
			return writeError(stderr, usageError("get requires key"))
		}
		store, err := loadStore(storePath)
		if err != nil {
			return writeError(stderr, err)
		}
		value, ok := store[cmd.args[0]]
		if !ok {
			return writeError(stderr, notFoundError(cmd.args[0]))
		}
		if _, err := fmt.Fprintln(stdout, value); err != nil {
			return writeError(stderr, operationalError("failed to write value", err))
		}
		return exitSuccess
	case "list":
		if len(cmd.args) != 0 {
			return writeError(stderr, usageError("list does not take any arguments"))
		}
		store, err := loadStore(storePath)
		if err != nil {
			return writeError(stderr, err)
		}
		if err := writeJSON(stdout, store); err != nil {
			return writeError(stderr, operationalError("failed to write store", err))
		}
		return exitSuccess
	case "delete":
		if len(cmd.args) != 1 {
			return writeError(stderr, usageError("delete requires key"))
		}
		store, err := loadStore(storePath)
		if err != nil {
			return writeError(stderr, err)
		}
		key := cmd.args[0]
		if !cmd.yes {
			confirmed, err := confirmDelete(stdin, stderr, key)
			if err != nil {
				return writeError(stderr, err)
			}
			if !confirmed {
				return exitAborted
			}
		}
		if _, ok := store[key]; !ok {
			return writeError(stderr, notFoundError(key))
		}
		delete(store, key)
		if err := saveStore(storePath, store); err != nil {
			return writeError(stderr, err)
		}
		return exitSuccess
	default:
		return writeError(stderr, usageError(fmt.Sprintf("unknown command: %s", cmd.name)))
	}
}

func parseArgs(args []string) (command, error) {
	var cmd command
	index := 0

	for index < len(args) {
		arg := args[index]
		switch {
		case arg == "--help" || arg == "-h":
			cmd.help = true
			index++
		case arg == "--store":
			if index+1 >= len(args) {
				return command{}, usageError("flag needs an argument: --store")
			}
			cmd.storeFlagUsed = true
			cmd.storePath = args[index+1]
			index += 2
		case strings.HasPrefix(arg, "--store="):
			cmd.storeFlagUsed = true
			cmd.storePath = strings.TrimPrefix(arg, "--store=")
			index++
		case strings.HasPrefix(arg, "-"):
			return command{}, usageError(fmt.Sprintf("unknown flag: %s", arg))
		default:
			cmd.name = arg
			index++
			goto parseCommandArgs
		}
	}

	return cmd, nil

parseCommandArgs:
	switch cmd.name {
	case "version", "set", "get", "list", "delete":
	default:
		return command{}, usageError(fmt.Sprintf("unknown command: %s", cmd.name))
	}

	allowYes := cmd.name == "delete"
	parsingFlags := true

	for index < len(args) {
		arg := args[index]
		if parsingFlags && arg == "--" {
			parsingFlags = false
			index++
			continue
		}
		if parsingFlags {
			switch {
			case arg == "--help" || arg == "-h":
				cmd.help = true
				index++
				continue
			case arg == "--store":
				if index+1 >= len(args) {
					return command{}, usageError("flag needs an argument: --store")
				}
				cmd.storeFlagUsed = true
				cmd.storePath = args[index+1]
				index += 2
				continue
			case strings.HasPrefix(arg, "--store="):
				cmd.storeFlagUsed = true
				cmd.storePath = strings.TrimPrefix(arg, "--store=")
				index++
				continue
			case arg == "--yes":
				if !allowYes {
					return command{}, usageError(fmt.Sprintf("unknown flag: %s", arg))
				}
				cmd.yes = true
				index++
				continue
			case strings.HasPrefix(arg, "-"):
				return command{}, usageError(fmt.Sprintf("unknown flag: %s", arg))
			}
		}

		cmd.args = append(cmd.args, arg)
		index++
	}

	return cmd, nil
}

func resolveStorePath(storeFlagUsed bool, flagValue string) (string, error) {
	if storeFlagUsed {
		if flagValue == "" {
			return "", usageError("store path is empty")
		}
		return flagValue, nil
	}

	if envValue, ok := os.LookupEnv(storeEnv); ok {
		if envValue == "" {
			return "", usageError("store path is empty")
		}
		return envValue, nil
	}

	return defaultStorePath, nil
}

func loadStore(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return map[string]string{}, nil
		}
		return nil, operationalError("failed to load store", err)
	}

	if !jsonObjectBytes(data) {
		return nil, usageError("store file must contain a JSON object")
	}

	store := map[string]string{}
	if err := json.Unmarshal(data, &store); err != nil {
		return nil, usageError(fmt.Sprintf("invalid store file: %v", err))
	}

	return store, nil
}

func saveStore(path string, store map[string]string) error {
	data, err := json.Marshal(store)
	if err != nil {
		return operationalError("failed to encode store", err)
	}

	dir := filepath.Dir(path)
	if dir == "" {
		dir = "."
	}

	tempFile, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return operationalError("failed to save store", err)
	}

	tempName := tempFile.Name()
	removeTemp := true
	defer func() {
		if removeTemp {
			_ = os.Remove(tempName)
		}
	}()

	if _, err := tempFile.Write(data); err != nil {
		_ = tempFile.Close()
		return operationalError("failed to save store", err)
	}
	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()
		return operationalError("failed to save store", err)
	}
	if err := tempFile.Close(); err != nil {
		return operationalError("failed to save store", err)
	}
	if err := os.Rename(tempName, path); err != nil {
		return operationalError("failed to save store", err)
	}

	removeTemp = false
	return nil
}

func confirmDelete(stdin io.Reader, stderr io.Writer, key string) (bool, error) {
	if _, err := fmt.Fprintf(stderr, "Delete key %q? [y/N]: ", key); err != nil {
		return false, operationalError("failed to write confirmation prompt", err)
	}

	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, operationalError("failed to read confirmation", err)
	}

	answer := strings.TrimSpace(line)
	return answer == "y" || answer == "yes", nil
}

func jsonObjectBytes(data []byte) bool {
	trimmed := bytes.TrimSpace(data)
	return len(trimmed) >= 2 && trimmed[0] == '{' && trimmed[len(trimmed)-1] == '}'
}

func writeJSON(w io.Writer, value any) error {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(value)
}

func writeError(w io.Writer, err error) int {
	var cliErr *cliError
	if errors.As(err, &cliErr) {
		_, _ = fmt.Fprintln(w, cliErr.message)
		return cliErr.code
	}
	_, _ = fmt.Fprintln(w, err.Error())
	return exitUsage
}

func usageError(message string) error {
	return &cliError{code: exitUsage, message: message}
}

func notFoundError(key string) error {
	return &cliError{code: exitMissing, message: fmt.Sprintf("key not found: %s", key)}
}

func operationalError(message string, err error) error {
	return &cliError{code: exitUsage, message: fmt.Sprintf("%s: %v", message, err)}
}

func rootUsage() string {
	return "usage: kv [--store PATH] <command> [args]\nrun 'kv --help' for more information"
}

func writeRootHelp(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage:")
	_, _ = fmt.Fprintln(w, "  kv [--store PATH] <command> [args]")
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "Commands:")
	_, _ = fmt.Fprintln(w, "  version")
	_, _ = fmt.Fprintln(w, "  set")
	_, _ = fmt.Fprintln(w, "  get")
	_, _ = fmt.Fprintln(w, "  list")
	_, _ = fmt.Fprintln(w, "  delete")
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "Global Flags:")
	_, _ = fmt.Fprintln(w, "  --store PATH")
	_, _ = fmt.Fprintln(w, "  --help, -h")
}

func writeCommandHelp(w io.Writer, name string) {
	switch name {
	case "version":
		_, _ = fmt.Fprintln(w, "Usage:")
		_, _ = fmt.Fprintln(w, "  kv [--store PATH] version")
	case "set":
		_, _ = fmt.Fprintln(w, "Usage:")
		_, _ = fmt.Fprintln(w, "  kv [--store PATH] set <key> <value>")
	case "get":
		_, _ = fmt.Fprintln(w, "Usage:")
		_, _ = fmt.Fprintln(w, "  kv [--store PATH] get <key>")
	case "list":
		_, _ = fmt.Fprintln(w, "Usage:")
		_, _ = fmt.Fprintln(w, "  kv [--store PATH] list")
	case "delete":
		_, _ = fmt.Fprintln(w, "Usage:")
		_, _ = fmt.Fprintln(w, "  kv [--store PATH] delete [--yes] <key>")
	default:
		writeRootHelp(w)
	}
}
