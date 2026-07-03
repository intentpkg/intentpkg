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

type Task struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

type Store struct {
	Tasks  []Task `json:"tasks"`
	NextID int    `json:"next_id"`
}

func getStorePath() string {
	if p := os.Getenv("TDO_FILE"); p != "" {
		return p
	}
	return "tdo.json"
}

func loadStore() (*Store, error) {
	path := getStorePath()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &Store{Tasks: []Task{}, NextID: 1}, nil
		}
		return nil, err
	}
	var s Store
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	if s.NextID == 0 {
		s.NextID = 1
	}
	return &s, nil
}

func saveStore(s *Store) error {
	path := getStorePath()
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}

	// Write atomically: write to temp file, then rename
	dir := filepath.Dir(path)
	if dir == "" {
		dir = "."
	}
	tmpFile, err := os.CreateTemp(dir, ".tdo-tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()

	if _, err := tmpFile.Write(data); err != nil {
		tmpFile.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmpFile.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}

	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return nil
}

func cmdVersion() error {
	obj := map[string]string{
		"name":    "tdo",
		"version": "1.0.0",
	}
	data, _ := json.Marshal(obj)
	fmt.Println(string(data))
	return nil
}

func cmdAdd(args []string) error {
	if len(args) == 0 {
		fmt.Fprintf(os.Stderr, "add: missing text argument\n")
		os.Exit(2)
	}
	text := args[0]

	s, err := loadStore()
	if err != nil {
		return err
	}

	id := s.NextID
	s.Tasks = append(s.Tasks, Task{ID: id, Text: text, Done: false})
	s.NextID++

	if err := saveStore(s); err != nil {
		return err
	}

	fmt.Println(id)
	return nil
}

func cmdList() error {
	s, err := loadStore()
	if err != nil {
		return err
	}

	data, _ := json.Marshal(s.Tasks)
	fmt.Println(string(data))
	return nil
}

func cmdDone(args []string) error {
	if len(args) == 0 {
		fmt.Fprintf(os.Stderr, "done: missing id argument\n")
		os.Exit(2)
	}

	id, err := strconv.Atoi(args[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "done: id must be an integer\n")
		os.Exit(2)
	}

	s, err := loadStore()
	if err != nil {
		return err
	}

	found := false
	for i := range s.Tasks {
		if s.Tasks[i].ID == id {
			s.Tasks[i].Done = true
			found = true
			break
		}
	}

	if !found {
		fmt.Fprintf(os.Stderr, "done: task %d not found\n", id)
		os.Exit(4)
	}

	if err := saveStore(s); err != nil {
		return err
	}

	return nil
}

func cmdRm(args []string) error {
	if len(args) == 0 {
		fmt.Fprintf(os.Stderr, "rm: missing id argument\n")
		os.Exit(2)
	}

	id, err := strconv.Atoi(args[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "rm: id must be an integer\n")
		os.Exit(2)
	}

	s, err := loadStore()
	if err != nil {
		return err
	}

	found := false
	for _, t := range s.Tasks {
		if t.ID == id {
			found = true
			break
		}
	}

	if !found {
		fmt.Fprintf(os.Stderr, "rm: task %d not found\n", id)
		os.Exit(4)
	}

	// Prompt for confirmation
	fmt.Fprintf(os.Stderr, "remove task %d? [y/N] ", id)
	scanner := bufio.NewScanner(os.Stdin)
	if !scanner.Scan() {
		return nil
	}
	reply := strings.TrimSpace(scanner.Text())

	if reply != "y" {
		return nil
	}

	// Remove the task
	newTasks := []Task{}
	for _, t := range s.Tasks {
		if t.ID != id {
			newTasks = append(newTasks, t)
		}
	}
	s.Tasks = newTasks

	if err := saveStore(s); err != nil {
		return err
	}

	return nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: tdo <command> [args]\n")
		os.Exit(2)
	}

	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "version":
		err = cmdVersion()
	case "add":
		err = cmdAdd(args)
	case "list":
		err = cmdList()
	case "done":
		err = cmdDone(args)
	case "rm":
		err = cmdRm(args)
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", cmd)
		os.Exit(2)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
