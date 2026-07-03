// tdo — a tiny task list CLI. Implements spec.md; the frozen e2e suite is the
// contract. Tasks live in a JSON store ($TDO_FILE, default tdo.json); structured
// JSON goes to stdout, human diagnostics to stderr.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const version = "0.1.0"

const (
	exitOK       = 0
	exitUsage    = 2
	exitNotFound = 4
)

type task struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// store is the on-disk shape: the task list plus the monotonic id high-water
// mark, so a removed id is never reused even after the task is gone.
type store struct {
	NextID int    `json:"next_id"`
	Tasks  []task `json:"tasks"`
}

func storePath() string {
	if p := os.Getenv("TDO_FILE"); p != "" {
		return p
	}
	return "tdo.json"
}

func load(path string) (*store, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return &store{NextID: 1, Tasks: []task{}}, nil
	}
	if err != nil {
		return nil, err
	}
	var s store
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	if s.Tasks == nil {
		s.Tasks = []task{}
	}
	if s.NextID == 0 {
		s.NextID = 1
	}
	return &s, nil
}

// save writes atomically: temp file in the same dir, then rename, so a crash
// mid-write cannot corrupt the store.
func save(path string, s *store) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tdo-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, path)
}

func usage(msg string) int {
	fmt.Fprintln(os.Stderr, "Error: "+msg)
	return exitUsage
}

func notFound(id int) int {
	fmt.Fprintf(os.Stderr, "Error: task %d not found\n", id)
	return exitNotFound
}

func parseID(arg string) (int, bool) {
	id, err := strconv.Atoi(arg)
	if err != nil {
		return 0, false
	}
	return id, true
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin *os.File, stdout, stderr *os.File) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "Error: no command (try: version, add, list, count, done, rm)")
		return exitUsage
	}
	path := storePath()
	switch args[0] {
	case "version":
		json.NewEncoder(stdout).Encode(map[string]string{"name": "tdo", "version": version})
		return exitOK

	case "add":
		if len(args) < 2 || strings.TrimSpace(args[1]) == "" {
			fmt.Fprintln(stderr, "Error: add requires task text")
			return exitUsage
		}
		s, err := load(path)
		if err != nil {
			fmt.Fprintln(stderr, "Error: "+err.Error())
			return exitUsage
		}
		id := s.NextID
		s.Tasks = append(s.Tasks, task{ID: id, Text: args[1], Done: false})
		s.NextID = id + 1
		if err := save(path, s); err != nil {
			fmt.Fprintln(stderr, "Error: "+err.Error())
			return exitUsage
		}
		fmt.Fprintln(stdout, id)
		return exitOK

	case "list":
		s, err := load(path)
		if err != nil {
			fmt.Fprintln(stderr, "Error: "+err.Error())
			return exitUsage
		}
		json.NewEncoder(stdout).Encode(s.Tasks)
		return exitOK

	case "count":
		s, err := load(path)
		if err != nil {
			fmt.Fprintln(stderr, "Error: "+err.Error())
			return exitUsage
		}
		json.NewEncoder(stdout).Encode(map[string]int{"count": len(s.Tasks)})
		return exitOK

	case "done":
		if len(args) < 2 {
			return usage("done requires a task id")
		}
		id, ok := parseID(args[1])
		if !ok {
			return usage("task id must be an integer")
		}
		s, err := load(path)
		if err != nil {
			fmt.Fprintln(stderr, "Error: "+err.Error())
			return exitUsage
		}
		for i := range s.Tasks {
			if s.Tasks[i].ID == id {
				s.Tasks[i].Done = true
				if err := save(path, s); err != nil {
					fmt.Fprintln(stderr, "Error: "+err.Error())
					return exitUsage
				}
				return exitOK
			}
		}
		return notFound(id)

	case "rm":
		if len(args) < 2 {
			return usage("rm requires a task id")
		}
		id, ok := parseID(args[1])
		if !ok {
			return usage("task id must be an integer")
		}
		s, err := load(path)
		if err != nil {
			fmt.Fprintln(stderr, "Error: "+err.Error())
			return exitUsage
		}
		idx := -1
		for i := range s.Tasks {
			if s.Tasks[i].ID == id {
				idx = i
				break
			}
		}
		if idx == -1 {
			return notFound(id)
		}
		fmt.Fprintf(stderr, "remove task %d? [y/N] ", id)
		reply, _ := bufio.NewReader(stdin).ReadString('\n')
		if strings.TrimSpace(reply) == "y" {
			s.Tasks = append(s.Tasks[:idx], s.Tasks[idx+1:]...)
			if err := save(path, s); err != nil {
				fmt.Fprintln(stderr, "Error: "+err.Error())
				return exitUsage
			}
		}
		return exitOK

	default:
		fmt.Fprintf(stderr, "Error: unknown command %q\n", args[0])
		return exitUsage
	}
}
