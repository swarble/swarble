package store

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/goccy/go-yaml"
)

// Agents and skills are Markdown files that start with YAML "front matter"
// between two "---" lines, as Claude Code's agents and the Agent Skills
// format have them:
//
//	---
//	name: Writer
//	model: sonnet
//	---
//
//	You write the way the company talks…

// readFrontMatter decodes the front matter of a Markdown file into front,
// and returns the text after it. A file without front matter is all text.
func readFrontMatter(data []byte, front any) (string, error) {
	head, body, ok := splitFrontMatter(string(data))
	if !ok {
		return body, nil
	}
	return body, yaml.Unmarshal([]byte(head), front)
}

// writeFrontMatter writes the Markdown file at path: fields as its front
// matter, then body. Fields it isn't given, which the file there may have,
// stay as they are (a skill's license, say), and a field given an empty
// value goes.
func writeFrontMatter(path string, fields yaml.MapSlice, body string) error {
	var front yaml.MapSlice
	if old, err := os.ReadFile(path); err == nil {
		if head, _, ok := splitFrontMatter(string(old)); ok {
			yaml.Unmarshal([]byte(head), &front) // if it can't be read, it is replaced
		}
	}
	for _, f := range fields {
		front = setField(front, f)
	}
	head, err := yaml.Marshal(front)
	if err != nil {
		return err
	}
	return writeFile(path, []byte("---\n"+string(head)+"---\n\n"+strings.TrimSpace(body)+"\n"))
}

// splitFrontMatter splits a Markdown file into its front matter and the
// text after it. It reports false if the file has no front matter.
func splitFrontMatter(s string) (head, body string, ok bool) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	rest, ok := strings.CutPrefix(s, "---\n")
	if ok {
		// The front matter ends at the next line of "---".
		head, body, ok = strings.Cut("\n"+rest+"\n", "\n---\n")
	}
	if !ok {
		return "", strings.TrimSpace(s), false
	}
	return head, strings.TrimSpace(body), true
}

// setField sets field f in front: in its place if front has it, at the end
// if not. An empty value takes it out.
func setField(front yaml.MapSlice, f yaml.MapItem) yaml.MapSlice {
	empty := reflect.ValueOf(f.Value).IsZero() ||
		(reflect.ValueOf(f.Value).Kind() == reflect.Slice && reflect.ValueOf(f.Value).Len() == 0)
	for i, old := range front {
		if old.Key == f.Key {
			if empty {
				return append(front[:i], front[i+1:]...)
			}
			front[i].Value = f.Value
			return front
		}
	}
	if empty {
		return front
	}
	return append(front, f)
}

// writeFile writes data to path whole: into a new file first, then in its
// place, so that nobody reads it half written.
func writeFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".swarble-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // if it wasn't renamed
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
