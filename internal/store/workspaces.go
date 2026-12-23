package store

import (
	"os"
	"path/filepath"
)

// An agent's workspace is the folder it works in, which nobody else sees:
// its scratch files, its copies of the code repositories (models.CodeFolder),
// its memory (models.AgentMemoryFile), and what Swarble and the runners keep
// of its runs (.memory/, .swarble/ and opencode's .opencode/). What it makes
// for people goes in the company's files folder (see files.go).

// workspace returns the workspace of agent id.
func (s *Store) workspace(id string) string { return filepath.Join(s.workspaces, id) }

// makeWorkspace makes the workspace of agent id. Its runs may be done by
// another user of the computer (see runner.Account), in the group of the
// workspaces folder: the group may write in it too.
func (s *Store) makeWorkspace(id string) error {
	dir := s.workspace(id)
	if err := os.Mkdir(dir, 0o770); err != nil && !os.IsExist(err) {
		return err
	}
	return os.Chmod(dir, 0o770|os.ModeSetgid)
}
