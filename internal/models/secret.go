package models

import (
	"regexp"
	"slices"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
)

// Secret is a password, token or key that agents' commands and scripts use,
// for a service Swarble has no other way to reach: SENTRY_AUTH_TOKEN for
// sentry-cli, STRIPE_API_KEY for a report script, or for a page they sign in
// to in their browser. The runs of the agents it was picked for
// (Agent.Secrets) get it as an environment variable of that name, can type
// it in the browser by that name, and are told what it is for. Its value is kept encrypted, and never shown again. A backup keeps
// every secret but not its value: restored, it is Missing until an admin
// enters the value again.
type Secret struct {
	Name        string `json:"name"`              // the environment variable, e.g. STRIPE_API_KEY
	Description string `json:"description"`       // what it is for, which agents are told
	Hint        string `json:"hint"`              // its last 4 characters, to tell which it is: "…cdef"
	Missing     bool   `json:"missing,omitempty"` // it has no value: it came from a backup
	UpdatedBy   string `json:"updated_by"`        // who changed it last
	UpdatedAt   int64  `json:"updated_at"`        // Unix milliseconds
}

// The longest description and value of a secret, in bytes.
const (
	MaxSecretDescription = 500
	MaxSecretValue       = 16 << 10
)

// secretName is what a secret's name looks like: an environment variable
// of capital letters, digits and underscores.
var secretName = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)

// reservedNames are environment variables that change how programs behave,
// or that Swarble and the runners set: no secret may have them.
var reservedNames = []string{
	"PATH", "HOME", "USER", "LOGNAME", "SHELL", "PWD", "TMPDIR", "TERM", "LANG", "IFS", "ENV", "BASH_ENV", "CDPATH",
	"PROMPT_COMMAND", "PS1", "PS4", "NODE_OPTIONS", "NODE_PATH", "PYTHONPATH", "PYTHONSTARTUP", "PYTHONHOME",
	"PERL5LIB", "PERL5OPT", "RUBYOPT", "RUBYLIB", "JAVA_TOOL_OPTIONS", "EDITOR", "VISUAL", "PAGER",
	"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "SSL_CERT_FILE", "SSL_CERT_DIR", "CURL_CA_BUNDLE",
	"GOOGLE_GENERATIVE_AI_API_KEY", "COMPOSE_PROJECT_NAME",
}

// reservedPrefixes start the names of more such variables.
var reservedPrefixes = []string{"LC_", "LD_", "DYLD_", "GIT_", "SSH_", "XDG_", "ANTHROPIC_", "CLAUDE_", "OPENAI_", "OPENCODE_", "SWARBLE_", "NPM_CONFIG_"}

// CheckSecretName returns what is wrong with name as a secret's, if
// anything, written for the admin who wrote it.
func CheckSecretName(name string) error {
	if !secretName.MatchString(name) {
		return i18n.Errorf("A secret's name is the environment variable it is in: capital letters, digits and underscores, like STRIPE_API_KEY.")
	}
	if slices.Contains(reservedNames, name) || slices.ContainsFunc(reservedPrefixes, func(p string) bool { return strings.HasPrefix(name, p) }) {
		return i18n.Errorf("%s changes how programs behave, or Swarble sets it: give the secret another name.", name)
	}
	return nil
}
