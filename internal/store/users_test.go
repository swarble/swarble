package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

const password = "correct horse battery"

func TestSetup(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	if needed, _ := s.SetupNeeded(ctx); !needed {
		t.Fatal("a new Swarble should need its first owner")
	}
	alex := models.User{Name: "Alex Morgan", Email: "alex@example.com"}
	u, err := s.Setup(ctx, " Acme ", "", alex, password)
	if err != nil {
		t.Fatal(err)
	}
	if u.Role != models.RoleOwner || u.Gravatar != models.GravatarHash("alex@example.com") {
		t.Fatalf("first person %+v", u)
	}
	if company, _ := s.Company(ctx); company != "Acme" {
		t.Fatalf("company %q", company)
	}
	if l, err := s.Language(ctx); err != nil || l.Code != models.DefaultLanguage {
		t.Fatalf("language after a setup that picked none: %+v, %v", l, err)
	}
	if _, err := s.Setup(ctx, "Acme", "", models.User{Name: "Eve", Email: "eve@example.com"}, password); !errors.Is(err, ErrSetupDone) {
		t.Fatalf("second setup: %v, want ErrSetupDone", err)
	}
	if got, err := s.UserByEmail(ctx, "ALEX@example.com"); err != nil || got.ID != u.ID {
		t.Fatalf("user by email: %+v, %v", got, err)
	}
	if _, err := s.UserByEmail(ctx, "nobody@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("user by an unknown email: %v", err)
	}
}

func TestLanguage(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	// A company set up before there was a choice has no language saved:
	// it works in the default one.
	if l, err := s.Language(ctx); err != nil || l.Code != models.DefaultLanguage || l.Name != "English" {
		t.Fatalf("language of a company that picked none: %+v, %v", l, err)
	}
	if _, err := s.Setup(ctx, "Acme", "EN", models.User{Name: "Alex", Email: "alex@example.com"}, password); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.Language(ctx); l.Code != "en" {
		t.Fatalf("language picked at setup: %+v", l)
	}
	if err := s.SetLanguage(ctx, "xx"); err == nil {
		t.Fatal("a language Swarble doesn't have was saved")
	}
	if err := s.SetLanguage(ctx, "en"); err != nil {
		t.Fatal(err)
	}
	// One Swarble no longer has, as after going back to an older version:
	// the default one.
	if err := setSetting(ctx, s.db, "language", "xx"); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.Language(ctx); l.Code != models.DefaultLanguage {
		t.Fatalf("language Swarble doesn't have: %+v", l)
	}

	// A message written in a transaction, which holds the database's only
	// connection, is in the company's language without asking it.
	done := make(chan string)
	go func() {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			done <- err.Error()
			return
		}
		defer tx.Rollback()
		done <- i18n.Language(s.WithLanguage(ctx))
	}()
	select {
	case got := <-done:
		if got != "en" {
			t.Fatalf("language in a transaction: %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("writing a message in a transaction waits for the database")
	}
}

func TestUsersAndSessions(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	alex, err := s.CreateUser(ctx, models.User{Name: "Alex Morgan", Email: "alex@example.com", Role: models.RoleOwner}, password)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateUser(ctx, models.User{Name: "Alex Again", Email: "ALEX@example.com", Role: models.RoleEditor}, password); !errors.Is(err, ErrExists) {
		t.Fatalf("second person with the same email: %v, want ErrExists", err)
	}
	sam, _ := s.CreateUser(ctx, models.User{Name: "Sam Lee", Email: "sam@example.com", Role: models.RoleEditor}, password)

	if u, err := s.CheckPassword(ctx, "Alex@Example.com", password); err != nil || u.ID != alex.ID {
		t.Fatalf("sign in: %+v, %v", u, err)
	}
	for _, tc := range [][2]string{{"alex@example.com", "wrong password"}, {"nobody@example.com", password}} {
		if _, err := s.CheckPassword(ctx, tc[0], tc[1]); !errors.Is(err, ErrNotFound) {
			t.Errorf("sign in as %s with %q: %v, want ErrNotFound", tc[0], tc[1], err)
		}
	}

	token, err := s.CreateSession(ctx, sam.ID)
	if err != nil {
		t.Fatal(err)
	}
	if u, err := s.SessionUser(ctx, token); err != nil || u.ID != sam.ID {
		t.Fatalf("session: %+v, %v", u, err)
	}
	if _, err := s.SessionUser(ctx, token+"x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("wrong token: %v", err)
	}
	s.DeleteSession(ctx, token)
	if _, err := s.SessionUser(ctx, token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("token after signing out: %v", err)
	}

	// The last owner stays an owner.
	if _, err := s.SetRole(ctx, alex.ID, models.RoleAdmin); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("last owner made an admin: %v", err)
	}
	if err := s.DeleteUser(ctx, alex.ID); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("last owner deleted: %v", err)
	}
	if _, err := s.SetRole(ctx, sam.ID, models.RoleOwner); err != nil {
		t.Fatal(err)
	}
	if u, err := s.SetRole(ctx, alex.ID, models.RoleUser); err != nil || u.Role != models.RoleUser {
		t.Fatalf("owner made a user, with another owner: %+v, %v", u, err)
	}

	// A profile is the organization's.
	if u, err := s.SetProfile(ctx, sam.ID, models.User{Title: " Head of sales ", About: "I sell."}); err != nil || u.Title != "Head of sales" || u.About != "I sell." {
		t.Fatalf("profile %+v, %v", u, err)
	}

	// Deleting someone signs them out.
	token, _ = s.CreateSession(ctx, alex.ID)
	if err := s.DeleteUser(ctx, alex.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionUser(ctx, token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("session of someone deleted: %v", err)
	}
	if users, _ := s.Users(ctx); len(users) != 1 || users[0].ID != sam.ID {
		t.Fatalf("people %+v", users)
	}
}

func TestInvites(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	alex, _ := s.CreateUser(ctx, models.User{Name: "Alex Morgan", Email: "alex@example.com", Role: models.RoleOwner}, password)

	invite, token, err := s.CreateInvite(ctx, models.RoleEditor, alex.ID)
	if err != nil || token == "" || invite.InvitedBy != "Alex Morgan" || invite.ExpiresAt-invite.CreatedAt != models.InviteLifetime {
		t.Fatalf("invite %+v, %q, %v", invite, token, err)
	}
	if got, err := s.Invite(ctx, token); err != nil || got.ID != invite.ID {
		t.Fatalf("invite by token: %+v, %v", got, err)
	}

	// Someone who has an account can't join again; the link still works.
	if _, err := s.AcceptInvite(ctx, token, models.User{Name: "Alex", Email: "alex@example.com"}, password); !errors.Is(err, ErrExists) {
		t.Fatalf("join with a taken email: %v, want ErrExists", err)
	}
	sam, err := s.AcceptInvite(ctx, token, models.User{Name: "Sam Lee", Email: "sam@example.com", Role: models.RoleAdmin}, password)
	if err != nil || sam.Role != models.RoleEditor {
		t.Fatalf("joined %+v, %v: want an editor, as invited", sam, err)
	}
	if _, err := s.AcceptInvite(ctx, token, models.User{Name: "Eve", Email: "eve@example.com"}, password); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second use of the link: %v, want ErrNotFound", err)
	}

	other, otherToken, _ := s.CreateInvite(ctx, models.RoleAdmin, alex.ID)
	if invites, _ := s.Invites(ctx); len(invites) != 1 || invites[0].ID != other.ID {
		t.Fatalf("open invites %+v, want only the unused one", invites)
	}
	if err := s.CancelInvite(ctx, other.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Invite(ctx, otherToken); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cancelled invite: %v", err)
	}
	if err := s.CancelInvite(ctx, invite.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cancel of a used invite: %v, want ErrNotFound", err)
	}
}
