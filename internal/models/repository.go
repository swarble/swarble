package models

import (
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/swarble/swarble/internal/i18n"
)

// Repository is a code repository that agents work on: one on GitHub or
// another git host, or a git repository in a folder of this computer. Each
// agent picked for it has its own copy, a git clone in its workspace
// (CodeFolder/<name>), which Swarble brings up to date before each run
// while the agent has nothing of its own in it.
type Repository struct {
	Name     string `json:"name"`      // its folder's name in a workspace's code/, e.g. "website"
	URL      string `json:"url"`       // where it is cloned from: a git URL, or a folder of this computer by its full path
	Branch   string `json:"branch"`    // the branch agents start from; "" for the repository's own
	HasToken bool   `json:"has_token"` // it has a token, for a private repository over HTTPS
	AddedBy  string `json:"added_by"`  // who added it
	AddedAt  int64  `json:"added_at"`  // Unix milliseconds
}

// CodeFolder is the folder of a workspace that holds its agent's copies of
// the code repositories.
const CodeFolder = "code"

// MaxRepositoryToken is the longest token Swarble keeps, in bytes.
const MaxRepositoryToken = 4096

// Local reports whether the repository is a folder of this computer.
func (r Repository) Local() bool { return filepath.IsAbs(r.URL) }

// gitURL is what a repository's address on a git host looks like:
// https://github.com/acme/website(.git), ssh://git@host/acme/website, or
// git@github.com:acme/website.git.
var gitURL = regexp.MustCompile(`^(https://|ssh://)[^\s]+$|^[A-Za-z0-9._-]+@[A-Za-z0-9.-]+:[^\s]+$`)

// branchName is what a branch's name looks like.
var branchName = regexp.MustCompile(`^[A-Za-z0-9._][A-Za-z0-9._/-]*$`)

// Validate reports what is wrong with the repository, if anything, written
// for the admin who added it.
func (r Repository) Validate() error {
	switch {
	case !ValidFolderName(r.Name):
		return i18n.Errorf("A repository's name is its folder's: lowercase letters, digits and hyphens, like website.")
	case strings.ContainsFunc(r.URL, unicode.IsControl):
		return i18n.Errorf("The address has characters a repository's can't have.")
	case !r.Local() && !gitURL.MatchString(r.URL):
		return i18n.Errorf("Write the repository's address, like https://github.com/acme/website, or the full path of a folder on this computer.")
	case r.Branch != "" && (!branchName.MatchString(r.Branch) || strings.Contains(r.Branch, "..")):
		return i18n.Errorf("That isn't a branch's name.")
	}
	return nil
}
