package models

import (
	"crypto/sha256"
	"encoding/hex"
	"net/mail"
	"slices"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
)

// The roles of a person in an organization, from the most it may do to the
// least. Each may do everything the ones after it may:
//
//   - a user works in the office: gives agents tasks, answers their
//     questions, replies, stops runs, talks with people, and uploads files;
//   - an editor also makes, changes and runs agents, their skills and
//     schedules, the memory, and deletes files and artifacts;
//   - an admin also manages people (not owners), AI, computer access, code
//     repositories, integrations, secrets, the budgets and the server, and
//     deletes agents;
//   - an owner also manages the owners, and resets the server.
//
// An organization always keeps an owner.
const (
	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleEditor = "editor"
	RoleUser   = "user"
)

// Roles are the roles, from the most a person may do to the least.
var Roles = []string{RoleOwner, RoleAdmin, RoleEditor, RoleUser}

// ValidRole reports whether role is one of Roles.
func ValidRole(role string) bool { return slices.Contains(Roles, role) }

// RoleAtLeast reports whether role may do everything min may. A role that
// isn't one of Roles, such as "" for someone who isn't a member, may do
// nothing.
func RoleAtLeast(role, min string) bool {
	i, j := slices.Index(Roles, role), slices.Index(Roles, min)
	return i >= 0 && j >= 0 && i <= j
}

// User is a person who can sign in, as a member of an organization: their
// role and profile are the organization's, as one can have another title in
// each.
type User struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Email        string `json:"email"`
	Role         string `json:"role"`           // one of Roles; "" if they aren't a member
	Title        string `json:"title"`          // what they do, in a few words, such as "Head of marketing"
	About        string `json:"about"`          // what they say about themselves, which agents are told
	Gravatar     string `json:"gravatar"`       // the hash of their email that Gravatar knows their picture by (see GravatarHash)
	CreatedAt    int64  `json:"created_at"`     // Unix milliseconds
	LastActiveAt int64  `json:"last_active_at"` // when they last used Swarble; 0 if never
}

// GravatarHash is what Gravatar knows the picture of email by: the SHA-256 of
// the address, trimmed and in lower case.
func GravatarHash(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	return hex.EncodeToString(sum[:])
}

// MinPassword is the shortest password Swarble takes, in characters.
const MinPassword = 8

// The longest name, email, password, company name, title and about Swarble
// takes, in bytes. bcrypt reads at most 72 bytes of a password.
const (
	MaxUserName = 100
	MaxEmail    = 254
	MaxPassword = 72
	MaxCompany  = 100
	MaxTitle    = 60
	MaxAbout    = 500
)

// CheckNewUser reports what is wrong with the name, email and password of a
// new person, if anything. Its error is written for that person.
func CheckNewUser(name, email, password string) error {
	if err := CheckName(name); err != nil {
		return err
	}
	if !ValidEmail(email) {
		return i18n.Errorf("Write an email address, like alex@example.com.")
	}
	return CheckPassword(password)
}

// CheckName reports what is wrong with a person's name, if anything.
func CheckName(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return i18n.Errorf("Write your name.")
	case len(name) > MaxUserName:
		return i18n.Errorf("The name is too long.")
	}
	return nil
}

// CheckProfile reports what is wrong with a person's title and about, if
// anything.
func CheckProfile(title, about string) error {
	switch {
	case len([]rune(strings.TrimSpace(title))) > MaxTitle:
		return i18n.Errorf("The title is too long: at most 60 characters.")
	case len([]rune(strings.TrimSpace(about))) > MaxAbout:
		return i18n.Errorf("What you say about yourself is too long: at most 500 characters.")
	}
	return nil
}

// CheckPassword reports what is wrong with a new password, if anything.
func CheckPassword(password string) error {
	switch {
	case len([]rune(password)) < MinPassword:
		return i18n.Errorf("The password needs at least 8 characters.")
	case len(password) > MaxPassword:
		return i18n.Errorf("The password is too long: at most 72 bytes.")
	}
	return nil
}

// ValidEmail reports whether email is an email address and nothing more.
func ValidEmail(email string) bool {
	a, err := mail.ParseAddress(email)
	return err == nil && a.Address == email && a.Name == "" && len(email) <= MaxEmail
}
