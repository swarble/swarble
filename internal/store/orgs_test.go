package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

// A Swarble from before organizations is the home organization: its first
// admin is the owner, its other admins stay admins, its members become
// editors, and an invite of then still works, to it.
func TestPeopleOfBeforeOrganizations(t *testing.T) {
	dir := t.TempDir()
	old := oldDatabase(t, dir, 14) // the last Swarble before organizations
	for _, q := range []string{
		"INSERT INTO users (name, email, password_hash, role, created_at) VALUES ('Alex', 'alex@example.com', 'x', 'admin', 1)",
		"INSERT INTO users (name, email, password_hash, role, created_at) VALUES ('Sam', 'sam@example.com', 'x', 'member', 2)",
		"INSERT INTO users (name, email, password_hash, role, created_at) VALUES ('Kim', 'kim@example.com', 'x', 'admin', 3)",
		"INSERT INTO invites (token_hash, role, created_by, created_at, expires_at) VALUES ('" + hashToken("tok") + "', 'member', 1, 1, 99999999999999)",
	} {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()
	s, err := Open(dir, "", templates)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	users, err := s.Users(ctx)
	if err != nil || len(users) != 3 {
		t.Fatalf("people %+v, %v", users, err)
	}
	want := map[string]string{"Alex": models.RoleOwner, "Sam": models.RoleEditor, "Kim": models.RoleAdmin}
	for _, u := range users {
		if u.Role != want[u.Name] {
			t.Errorf("%s is %q, want %q", u.Name, u.Role, want[u.Name])
		}
	}
	if in, err := s.Invite(ctx, "tok"); err != nil || in.Role != models.RoleEditor {
		t.Fatalf("invite of before %+v, %v", in, err)
	}
	if !validOrgID(s.OrgID()) {
		t.Fatalf("home organization %q", s.OrgID())
	}
	// Opening it again keeps the same organization.
	s.Close()
	again, err := Open(dir, "", templates)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if again.OrgID() != s.OrgID() {
		t.Fatalf("home organization %q, then %q", s.OrgID(), again.OrgID())
	}
}

// Another organization has a database and a folder of its own, in orgs/<ID>/,
// and its own members; people sign in to the server as they do to the home
// organization.
func TestOtherOrganization(t *testing.T) {
	ctx := context.Background()
	home := open(t)
	alex, err := home.Setup(ctx, "Acme", "", models.User{Name: "Alex Morgan", Email: "alex@example.com"}, password)
	if err != nil {
		t.Fatal(err)
	}
	o, org, err := home.CreateOrg(ctx, " Beta ", alex.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer org.Close()
	if o.Folder != "orgs/"+o.ID || o.Role != models.RoleOwner || org.OrgID() != o.ID || o.ID == home.OrgID() {
		t.Fatalf("organization %+v, store of %q", o, org.OrgID())
	}
	for _, f := range []string{"swarble.db", "secret.key", "agents", "workspaces", "memory", "files", "artifacts"} {
		if _, err := os.Stat(filepath.Join(home.dir, "orgs", o.ID, f)); err != nil {
			t.Errorf("its folder has no %s: %v", f, err)
		}
	}
	if name, _ := org.Company(ctx); name != "Beta" {
		t.Fatalf("its name %q", name)
	}
	if name, _ := home.Company(ctx); name != "Acme" {
		t.Fatalf("the home organization's name %q", name)
	}

	// Its members are its own, with their roles there.
	sam, err := org.CreateUser(ctx, models.User{Name: "Sam Lee", Email: "sam@example.com", Role: models.RoleUser}, password)
	if err != nil || sam.Role != models.RoleUser {
		t.Fatalf("member %+v, %v", sam, err)
	}
	if _, err := home.User(ctx, sam.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a member of the other organization in the home one: %v", err)
	}
	if u, err := home.CheckPassword(ctx, "sam@example.com", password); err != nil || u.Role != "" {
		t.Fatalf("signing in to the server: %+v, %v", u, err)
	}
	orgs, err := home.MemberOrgs(ctx, alex.ID)
	if err != nil || len(orgs) != 2 || orgs[0].ID != home.OrgID() || orgs[1].ID != o.ID {
		t.Fatalf("Alex's organizations %+v, %v", orgs, err)
	}

	// Its data is its own.
	if _, err := org.CreateAgent(ctx, writer, ""); err != nil {
		t.Fatal(err)
	}
	if agents, _ := home.Agents(ctx); len(agents) != 0 {
		t.Fatalf("the home organization's agents %+v", agents)
	}

	// Taken out of their last organization, a person's account goes.
	if err := org.DeleteUser(ctx, sam.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := home.CheckPassword(ctx, "sam@example.com", password); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an account with no organization: %v", err)
	}
	reopened, err := home.OpenOrg(ctx, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	reopened.Close()
	if _, err := home.OpenOrg(ctx, home.OrgID()); err == nil {
		t.Fatal("the home organization opened as another")
	}
}
