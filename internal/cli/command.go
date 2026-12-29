package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// commandFolders are folders a Mac's terminals look in for commands from
// the start, in the order swarble install tries them: /usr/local/bin,
// which every Mac's PATH has (/etc/paths), even before the folder exists;
// then Homebrew's, on a Mac with Homebrew, if the PATH has it.
var commandFolders = []string{"/usr/local/bin", "/opt/homebrew/bin"}

// commandProfiles are the shell profiles a new terminal reads, by shell,
// where swarble install adds its folder to the PATH when no folder of
// commandFolders takes a link.
var commandProfiles = map[string]string{"zsh": ".zshrc", "bash": ".bash_profile"}

// profileLine is what swarble install adds to a shell profile.
const profileLine = `export PATH="$HOME/.local/bin:$PATH" # the swarble command (swarble install added this)`

// typeable makes the swarble command at bin one that a terminal finds when
// someone types swarble, on a Mac: the folder of bin, ~/.local/bin, isn't on
// a new Mac's PATH. It links bin into the first folder of commandFolders it
// may write in, which stays good as swarble updates bin in place. If it may
// write in none and ask is set (a person runs it in a terminal), it offers
// to link it into /usr/local/bin with sudo, which asks for their password.
// Else it adds the folder to the PATH in the shell's profile, for new
// terminals. It says what it did, and returns an error only for what went
// wrong on the way.
func typeable(bin string, ask bool) error {
	if onPath(filepath.Dir(bin)) {
		return nil
	}
	other := false // /usr/local/bin has a swarble that isn't ours
	for _, dir := range commandFolders {
		if dir != commandFolders[0] && !onPath(dir) {
			continue
		}
		switch err := linkInto(dir, bin); {
		case err == nil:
			fmt.Printf("  Typed in a terminal, swarble runs it: %s links to it.\n", filepath.Join(dir, "swarble"))
			return nil
		case errors.Is(err, errOther):
			fmt.Printf("  %s is another program: swarble install leaves it.\n", filepath.Join(dir, "swarble"))
			other = other || dir == commandFolders[0]
		}
	}
	dir := commandFolders[0]
	link := filepath.Join(dir, "swarble")
	if ask && !other {
		fmt.Printf("\nTo type swarble in any terminal, link it in %s? macOS asks for your password. [Y/n] ", dir)
		if answer := strings.ToLower(newPrompter().line()); answer == "" || answer == "y" || answer == "yes" {
			if err := sudo("mkdir", "-p", dir); err == nil {
				if err := sudo("ln", "-sfn", bin, link); err == nil {
					fmt.Printf("  Typed in a terminal, swarble runs it: %s links to it.\n", link)
					return nil
				}
			}
			fmt.Println("  That didn't work: Swarble adds its folder to your shell's PATH instead.")
		}
	}
	return addToProfile(bin)
}

// errOther is a file in the way of the link that isn't one of swarble's.
var errOther = errors.New("another program is there")

// linkInto links bin into dir as swarble, in place of a link to another
// swarble, as an older install made; never over another program, or a link
// to one.
func linkInto(dir, bin string) error {
	link := filepath.Join(dir, "swarble")
	if target, err := os.Readlink(link); err == nil {
		if target == bin {
			return nil
		}
		if filepath.Base(target) != "swarble" {
			return errOther
		}
		if err := os.Remove(link); err != nil {
			return err
		}
	} else if _, err := os.Lstat(link); err == nil {
		return errOther
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Symlink(bin, link)
}

// sudo runs a command as root, in the terminal, which asks for the
// password.
func sudo(args ...string) error {
	cmd := exec.Command("sudo", args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// addToProfile adds the folder of bin to the PATH in the profile of the
// person's shell, unless it is there already, and says so: new terminals
// find swarble.
func addToProfile(bin string) error {
	name, ok := commandProfiles[filepath.Base(os.Getenv("SHELL"))]
	if !ok {
		name = commandProfiles["zsh"] // a Mac's shell
	}
	profile := filepath.Join(home(), name)
	data, err := os.ReadFile(profile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if !strings.Contains(string(data), profileLine) {
		f, err := os.OpenFile(profile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		lead := "\n"
		if len(data) == 0 || strings.HasSuffix(string(data), "\n") {
			lead = ""
		}
		if _, err := f.WriteString(lead + profileLine + "\n"); err != nil {
			f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	fmt.Printf("  %s is on your PATH in %s: a new terminal finds swarble. In this one, run: export PATH=\"%s:$PATH\"\n", filepath.Dir(bin), profile, filepath.Dir(bin))
	return nil
}
