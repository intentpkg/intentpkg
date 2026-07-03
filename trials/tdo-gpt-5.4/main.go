package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	toolName     = "tdo"
	defaultStore = "tdo.json"
	envStore     = "TDO_FILE"
	exitSuccess  = 0
	exitUsage    = 2
	exitNotFound = 4
)

var version = "v0.0.0"

type task struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

type store struct {
	NextID int    `json:"next_id"`
	Tasks  []task `json:"tasks"`
}

type storedObject struct {
	NextID *int   `json:"next_id"`
	LastID *int   `json:"last_id"`
	Tasks  []task `json:"tasks"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return usageError(stderr, "usage: tdo <command>")
	}

	switch args[0] {
	case "--help", "-h", "help":
		printHelp(stdout)
		return exitSuccess
	case "version":
		return runVersion(args[1:], stdout, stderr)
	case "add":
		return runAdd(args[1:], stdout, stderr)
	case "list":
		return runList(args[1:], stdout, stderr)
	case "done":
		return runDone(args[1:], stdout, stderr)
	case "rm":
		return runRemove(args[1:], stdin, stdout, stderr)
	default:
		return usageError(stderr, fmt.Sprintf("unknown command: %s", args[0]))
	}
}

func runVersion(args []string, stdout, stderr io.Writer) int {
	if wantsHelp(args) {
		fmt.Fprintln(stdout, "usage: tdo version")
		return exitSuccess
	}
	if len(args) != 0 {
		return usageError(stderr, "usage: tdo version")
	}

	return writeJSON(stdout, stderr, struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}{
		Name:    toolName,
		Version: version,
	})
}

func runAdd(args []string, stdout, stderr io.Writer) int {
	if wantsHelp(args) {
		fmt.Fprintln(stdout, "usage: tdo add <text>")
		return exitSuccess
	}
	if len(args) == 0 {
		return usageError(stderr, "usage: tdo add <text>")
	}

	path := storePath()
	s, err := loadStore(path)
	if err != nil {
		return ioError(stderr, err)
	}

	text := strings.Join(args, " ")
	id := s.NextID
	if id <= 0 {
		id = nextIDForTasks(s.Tasks)
	}

	s.Tasks = append(s.Tasks, task{
		ID:   id,
		Text: text,
		Done: false,
	})
	s.NextID = id + 1

	if err := saveStore(path, s); err != nil {
		return ioError(stderr, err)
	}

	_, err = fmt.Fprintln(stdout, id)
	if err != nil {
		return ioError(stderr, err)
	}
	return exitSuccess
}

func runList(args []string, stdout, stderr io.Writer) int {
	if wantsHelp(args) {
		fmt.Fprintln(stdout, "usage: tdo list")
		return exitSuccess
	}
	if len(args) != 0 {
		return usageError(stderr, "usage: tdo list")
	}

	s, err := loadStore(storePath())
	if err != nil {
		return ioError(stderr, err)
	}

	return writeJSON(stdout, stderr, s.Tasks)
}

func runDone(args []string, stdout, stderr io.Writer) int {
	if wantsHelp(args) {
		fmt.Fprintln(stdout, "usage: tdo done <id>")
		return exitSuccess
	}

	id, ok := parseIDArg(args)
	if !ok {
		return usageError(stderr, "usage: tdo done <id>")
	}

	path := storePath()
	s, err := loadStore(path)
	if err != nil {
		return ioError(stderr, err)
	}

	index := findTaskIndex(s.Tasks, id)
	if index < 0 {
		return notFoundError(stderr, id)
	}

	s.Tasks[index].Done = true
	if err := saveStore(path, s); err != nil {
		return ioError(stderr, err)
	}

	return exitSuccess
}

func runRemove(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if wantsHelp(args) {
		fmt.Fprintln(stdout, "usage: tdo rm <id>")
		return exitSuccess
	}

	id, ok := parseIDArg(args)
	if !ok {
		return usageError(stderr, "usage: tdo rm <id>")
	}

	path := storePath()
	s, err := loadStore(path)
	if err != nil {
		return ioError(stderr, err)
	}

	index := findTaskIndex(s.Tasks, id)
	if index < 0 {
		return notFoundError(stderr, id)
	}

	if _, err := fmt.Fprintf(stderr, "remove task %d? [y/N]", id); err != nil {
		return ioError(stderr, err)
	}

	reply, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return ioError(stderr, err)
	}

	if trimLineEnding(reply) != "y" {
		return exitSuccess
	}

	s.Tasks = append(s.Tasks[:index], s.Tasks[index+1:]...)
	if err := saveStore(path, s); err != nil {
		return ioError(stderr, err)
	}

	return exitSuccess
}

func wantsHelp(args []string) bool {
	return len(args) == 1 && (args[0] == "--help" || args[0] == "-h")
}

func parseIDArg(args []string) (int, bool) {
	if len(args) != 1 {
		return 0, false
	}

	id, err := strconv.Atoi(args[0])
	if err != nil {
		return 0, false
	}
	return id, true
}

func printHelp(stdout io.Writer) {
	fmt.Fprintln(stdout, "usage: tdo <command>")
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, "commands:")
	fmt.Fprintln(stdout, "  version")
	fmt.Fprintln(stdout, "  add")
	fmt.Fprintln(stdout, "  list")
	fmt.Fprintln(stdout, "  done")
	fmt.Fprintln(stdout, "  rm")
}

func storePath() string {
	if value, ok := os.LookupEnv(envStore); ok {
		return value
	}
	return defaultStore
}

func loadStore(path string) (store, error) {
	var s store

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return normalizeStore(s), nil
		}
		return s, err
	}

	if len(bytes.TrimSpace(data)) == 0 {
		return normalizeStore(s), nil
	}

	trimmed := bytes.TrimSpace(data)
	switch trimmed[0] {
	case '[':
		if err := json.Unmarshal(trimmed, &s.Tasks); err != nil {
			return s, err
		}
		s.NextID = nextIDForTasks(s.Tasks)
		return normalizeStore(s), nil
	case '{':
		var raw storedObject
		if err := json.Unmarshal(trimmed, &raw); err != nil {
			return s, err
		}
		s.Tasks = raw.Tasks
		s.NextID = nextIDForTasks(raw.Tasks)
		if raw.LastID != nil && *raw.LastID >= s.NextID {
			s.NextID = *raw.LastID + 1
		}
		if raw.NextID != nil && *raw.NextID > s.NextID {
			s.NextID = *raw.NextID
		}
		if s.NextID <= 0 {
			s.NextID = 1
		}
		return normalizeStore(s), nil
	default:
		return s, fmt.Errorf("invalid JSON in store")
	}
}

func saveStore(path string, s store) error {
	s = normalizeStore(s)

	data, err := json.Marshal(s)
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)
	base := filepath.Base(path)
	tmp, err := os.CreateTemp(dir, base+".tmp-*")
	if err != nil {
		return err
	}

	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	if err := os.Rename(tmpName, path); err != nil {
		return err
	}

	cleanup = false
	return syncDir(dir)
}

func syncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return nil
	}
	defer f.Close()
	return f.Sync()
}

func nextIDForTasks(tasks []task) int {
	maxID := 0
	for _, item := range tasks {
		if item.ID > maxID {
			maxID = item.ID
		}
	}
	return maxID + 1
}

func findTaskIndex(tasks []task, id int) int {
	for i, item := range tasks {
		if item.ID == id {
			return i
		}
	}
	return -1
}

func trimLineEnding(s string) string {
	s = strings.TrimSuffix(s, "\n")
	s = strings.TrimSuffix(s, "\r")
	return s
}

func normalizeStore(s store) store {
	if s.Tasks == nil {
		s.Tasks = []task{}
	}
	minNextID := nextIDForTasks(s.Tasks)
	if s.NextID < minNextID {
		s.NextID = minNextID
	}
	if s.NextID <= 0 {
		s.NextID = 1
	}
	return s
}

func writeJSON(w io.Writer, stderr io.Writer, v any) int {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		_, _ = fmt.Fprintf(stderr, "tdo: %v\n", err)
		return 1
	}
	return exitSuccess
}

func usageError(stderr io.Writer, message string) int {
	_, _ = fmt.Fprintln(stderr, message)
	return exitUsage
}

func notFoundError(stderr io.Writer, id int) int {
	_, _ = fmt.Fprintf(stderr, "task %d not found\n", id)
	return exitNotFound
}

func ioError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "tdo: %v\n", err)
	return 1
}
