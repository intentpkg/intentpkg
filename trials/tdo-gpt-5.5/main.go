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
	toolName       = "tdo"
	toolVersion    = "v0.0.0"
	defaultStore   = "tdo.json"
	exitUsageError = 2
	exitNotFound   = 4
)

type task struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

type store struct {
	Tasks  []task `json:"tasks"`
	NextID int    `json:"next_id"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: tdo <command>")
		return exitUsageError
	}

	if args[0] == "--help" || args[0] == "-h" {
		printHelp(stdout)
		return 0
	}

	switch args[0] {
	case "version":
		if helpRequested(args[1:]) {
			fmt.Fprintln(stdout, "usage: tdo version")
			return 0
		}
		if len(args) != 1 {
			fmt.Fprintln(stderr, "usage: tdo version")
			return exitUsageError
		}
		return writeJSON(stdout, map[string]string{"name": toolName, "version": toolVersion}, stderr)

	case "add":
		if helpRequested(args[1:]) {
			fmt.Fprintln(stdout, "usage: tdo add <text>")
			return 0
		}
		if len(args) != 2 {
			fmt.Fprintln(stderr, "usage: tdo add <text>")
			return exitUsageError
		}
		return addTask(args[1], stdout, stderr)

	case "list":
		if helpRequested(args[1:]) {
			fmt.Fprintln(stdout, "usage: tdo list")
			return 0
		}
		if len(args) != 1 {
			fmt.Fprintln(stderr, "usage: tdo list")
			return exitUsageError
		}
		return listTasks(stdout, stderr)

	case "done":
		if helpRequested(args[1:]) {
			fmt.Fprintln(stdout, "usage: tdo done <id>")
			return 0
		}
		if len(args) != 2 {
			fmt.Fprintln(stderr, "usage: tdo done <id>")
			return exitUsageError
		}
		id, ok := parseID(args[1])
		if !ok {
			fmt.Fprintln(stderr, "usage: tdo done <id>")
			return exitUsageError
		}
		return markDone(id, stderr)

	case "rm":
		if helpRequested(args[1:]) {
			fmt.Fprintln(stdout, "usage: tdo rm <id>")
			return 0
		}
		if len(args) != 2 {
			fmt.Fprintln(stderr, "usage: tdo rm <id>")
			return exitUsageError
		}
		id, ok := parseID(args[1])
		if !ok {
			fmt.Fprintln(stderr, "usage: tdo rm <id>")
			return exitUsageError
		}
		return removeTask(id, stdin, stderr)

	default:
		fmt.Fprintf(stderr, "unknown command: %s\n", args[0])
		return exitUsageError
	}
}

func printHelp(w io.Writer) {
	fmt.Fprintln(w, "usage: tdo <command> [args]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "commands:")
	fmt.Fprintln(w, "  version")
	fmt.Fprintln(w, "  add <text>")
	fmt.Fprintln(w, "  list")
	fmt.Fprintln(w, "  done <id>")
	fmt.Fprintln(w, "  rm <id>")
}

func helpRequested(args []string) bool {
	return len(args) == 1 && (args[0] == "--help" || args[0] == "-h")
}

func addTask(text string, stdout, stderr io.Writer) int {
	path := storePath()
	s, code := loadStoreForCommand(path, stderr)
	if code != 0 {
		return code
	}

	id := s.NextID
	s.NextID++
	s.Tasks = append(s.Tasks, task{ID: id, Text: text, Done: false})

	if err := saveStore(path, s); err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, id)
	return 0
}

func listTasks(stdout, stderr io.Writer) int {
	s, code := loadStoreForCommand(storePath(), stderr)
	if code != 0 {
		return code
	}
	if s.Tasks == nil {
		s.Tasks = []task{}
	}
	return writeJSON(stdout, s.Tasks, stderr)
}

func markDone(id int, stderr io.Writer) int {
	path := storePath()
	s, code := loadStoreForCommand(path, stderr)
	if code != 0 {
		return code
	}

	for i := range s.Tasks {
		if s.Tasks[i].ID == id {
			if !s.Tasks[i].Done {
				s.Tasks[i].Done = true
				if err := saveStore(path, s); err != nil {
					fmt.Fprintf(stderr, "error: %v\n", err)
					return 1
				}
			}
			return 0
		}
	}

	fmt.Fprintf(stderr, "task %d not found\n", id)
	return exitNotFound
}

func removeTask(id int, stdin io.Reader, stderr io.Writer) int {
	path := storePath()
	s, code := loadStoreForCommand(path, stderr)
	if code != 0 {
		return code
	}

	index := -1
	for i := range s.Tasks {
		if s.Tasks[i].ID == id {
			index = i
			break
		}
	}
	if index == -1 {
		fmt.Fprintf(stderr, "task %d not found\n", id)
		return exitNotFound
	}

	fmt.Fprintf(stderr, "remove task %d? [y/N]", id)
	reply, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		fmt.Fprintf(stderr, "\nerror: %v\n", err)
		return 1
	}
	if strings.TrimRight(reply, "\r\n") != "y" {
		return 0
	}

	s.Tasks = append(s.Tasks[:index], s.Tasks[index+1:]...)
	if s.Tasks == nil {
		s.Tasks = []task{}
	}
	if err := saveStore(path, s); err != nil {
		fmt.Fprintf(stderr, "\nerror: %v\n", err)
		return 1
	}
	return 0
}

func parseID(value string) (int, bool) {
	id, err := strconv.Atoi(value)
	if err != nil {
		return 0, false
	}
	return id, true
}

func storePath() string {
	if path := os.Getenv("TDO_FILE"); path != "" {
		return path
	}
	return defaultStore
}

func loadStoreForCommand(path string, stderr io.Writer) (store, int) {
	s, err := loadStore(path)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return store{}, 1
	}
	return s, 0
}

func loadStore(path string) (store, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return emptyStore(), nil
		}
		return store{}, err
	}

	if len(bytes.TrimSpace(data)) == 0 {
		return emptyStore(), nil
	}

	var tasks []task
	if err := json.Unmarshal(data, &tasks); err == nil {
		return normalizeStore(store{Tasks: tasks}), nil
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return store{}, fmt.Errorf("invalid store: %w", err)
	}

	s := emptyStore()
	if tasksRaw, ok := raw["tasks"]; ok {
		if err := json.Unmarshal(tasksRaw, &s.Tasks); err != nil {
			return store{}, fmt.Errorf("invalid tasks: %w", err)
		}
	}

	for _, key := range []string{"next_id", "nextId", "nextID"} {
		if rawValue, ok := raw[key]; ok {
			if err := json.Unmarshal(rawValue, &s.NextID); err != nil {
				return store{}, fmt.Errorf("invalid next id: %w", err)
			}
			return normalizeStore(s), nil
		}
	}

	for _, key := range []string{"last_id", "lastId", "lastID"} {
		if rawValue, ok := raw[key]; ok {
			var last int
			if err := json.Unmarshal(rawValue, &last); err != nil {
				return store{}, fmt.Errorf("invalid last id: %w", err)
			}
			s.NextID = last + 1
			return normalizeStore(s), nil
		}
	}

	return normalizeStore(s), nil
}

func emptyStore() store {
	return store{Tasks: []task{}, NextID: 1}
}

func normalizeStore(s store) store {
	if s.Tasks == nil {
		s.Tasks = []task{}
	}
	maxID := 0
	for _, t := range s.Tasks {
		if t.ID > maxID {
			maxID = t.ID
		}
	}
	if s.NextID <= maxID {
		s.NextID = maxID + 1
	}
	if s.NextID < 1 {
		s.NextID = 1
	}
	return s
}

func saveStore(path string, s store) error {
	s = normalizeStore(s)

	dir := filepath.Dir(path)
	base := filepath.Base(path)
	if dir == "" {
		dir = "."
	}

	file, err := os.CreateTemp(dir, "."+base+".tmp-")
	if err != nil {
		return err
	}
	tmpPath := file.Name()
	keepTemp := false
	defer func() {
		if !keepTemp {
			_ = os.Remove(tmpPath)
		}
	}()

	encoder := json.NewEncoder(file)
	if err := encoder.Encode(s); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}

	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	keepTemp = true

	syncDir(dir)
	return nil
}

func syncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	defer d.Close()
	_ = d.Sync()
}

func writeJSON(stdout io.Writer, value any, stderr io.Writer) int {
	if err := json.NewEncoder(stdout).Encode(value); err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	return 0
}
