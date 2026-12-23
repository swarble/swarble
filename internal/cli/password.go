package cli

import (
	"context"
	"crypto/rand"
	"fmt"

	"github.com/swarble/swarble/internal/store"
)

// passwordCmd gives the person whose email it is given a new password,
// which it prints, and signs them out everywhere: for an admin who forgot
// theirs, run on the server by whoever can open its terminal.
func passwordCmd(b Build, args []string) error {
	c, err := loadConfig()
	if err != nil {
		return err
	}
	fs := flags("password", "Usage: swarble password <email>\n\nGives that person a new password, which it prints, and signs them out everywhere: for an admin who forgot theirs.")
	c.addFlags(fs, "data", "files")
	if err := parse(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return usageError("whose password? swarble password <email>")
	}
	email := fs.Arg(0)
	st, err := store.Open(c.dataDir(), c.filesDir(), b.Templates)
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()
	u, err := st.UserByEmail(ctx, email)
	if err != nil {
		return fmt.Errorf("nobody signs in to the Swarble in %s as %s", c.dataDir(), email)
	}
	password := rand.Text() // 26 letters and digits
	if err := st.SetPassword(ctx, u.ID, password); err != nil {
		return err
	}
	fmt.Printf("%s's new password: %s\nThey are signed out everywhere. After signing in, they can choose another in Settings → My account.\n", u.Name, password)
	return nil
}
