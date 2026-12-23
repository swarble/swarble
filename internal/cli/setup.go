package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// setupCmd sets up a new Swarble from the terminal, as its setup page does:
// the company's name, and the owner's name, email and password. It
// asks for what its flags don't give.
func setupCmd(b Build, args []string) error {
	c, err := loadConfig()
	if err != nil {
		return err
	}
	var company, name, email string
	fs := flags("setup", "Usage: swarble setup [flags]\n\nSets up a new Swarble: the company's name, and you, its owner. It asks for what the flags don't give, and always for the password.")
	fs.StringVar(&company, "company", "", "the company's name")
	fs.StringVar(&name, "name", "", "your name")
	fs.StringVar(&email, "email", "", "your email, which you sign in with")
	c.addFlags(fs, "data", "files")
	if err := noArgs(fs, args); err != nil {
		return err
	}
	return setup(b, c, company, name, email)
}

// setup sets up the Swarble of c, asking for what isn't given.
func setup(b Build, c Config, company, name, email string) error {
	st, err := store.Open(c.dataDir(), c.filesDir(), b.Templates)
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()
	if needed, err := st.SetupNeeded(ctx); err != nil {
		return err
	} else if !needed {
		return fmt.Errorf("the Swarble in %s is set up already: sign in at %s", c.dataDir(), c.url())
	}

	in := newPrompter()
	fmt.Println("Set up Swarble: the company's name, and you, its owner.")
	company = in.ask("The company's name", company, func(v string) error {
		if v == "" || len(v) > models.MaxCompany {
			return errors.New("write the company's name, in at most 100 characters")
		}
		return nil
	})
	name = in.ask("Your name", name, models.CheckName)
	email = in.ask("Your email, to sign in with", email, func(v string) error {
		if !models.ValidEmail(v) {
			return errors.New("write an email address, like alex@example.com")
		}
		return nil
	})
	var password string
	for {
		if in.err != nil {
			return in.err
		}
		password = in.secret(fmt.Sprintf("A password, at least %d characters", models.MinPassword))
		if in.err != nil {
			return in.err
		}
		if err := models.CheckPassword(password); err != nil {
			if !in.terminal {
				return err
			}
			fmt.Println("  " + err.Error())
			continue
		}
		if in.terminal && in.secret("The password again") != password {
			fmt.Println("  The two don't match. Again:")
			continue
		}
		break
	}

	u, err := st.Setup(ctx, company, models.User{Name: name, Email: email}, password)
	if errors.Is(err, store.ErrSetupDone) {
		return errors.New("someone set it up meanwhile, on its page: sign in there")
	}
	if err != nil {
		return err
	}
	fmt.Printf("\nSwarble is set up for %s. Sign in at %s as %s.\n", company, c.url(), u.Email)
	return nil
}

// prompter asks questions in the terminal, or reads the answers a line
// each from what is piped in.
type prompter struct {
	r        *bufio.Reader
	terminal bool  // stdin is a terminal: it asks again after a wrong answer
	err      error // the first answer it couldn't read
}

func newPrompter() *prompter {
	info, err := os.Stdin.Stat()
	return &prompter{r: bufio.NewReader(os.Stdin), terminal: err == nil && info.Mode()&os.ModeCharDevice != 0}
}

// line reads a line, without its end.
func (p *prompter) line() string {
	s, err := p.r.ReadString('\n')
	if err != nil && s == "" && p.err == nil {
		p.err = errors.New("there was nothing more to read: run it in a terminal, or give the answers with its flags")
	}
	return strings.TrimSpace(s)
}

// ask asks for what label says, unless given has it already, until the
// answer passes check.
func (p *prompter) ask(label, given string, check func(string) error) string {
	v := strings.TrimSpace(given)
	for p.err == nil {
		if v == "" {
			fmt.Print(label + ": ")
			v = p.line()
		}
		err := check(v)
		if err == nil {
			return v
		}
		if !p.terminal {
			p.err = fmt.Errorf("%s: %v", strings.ToLower(label[:1])+label[1:], err)
			break
		}
		fmt.Println("  " + strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + ".")
		v = ""
	}
	return v
}

// secret asks for what label says without showing what is typed.
func (p *prompter) secret(label string) string {
	if p.err != nil {
		return ""
	}
	fmt.Print(label + ": ")
	if !p.terminal {
		return p.line()
	}
	echo(false)
	defer func() {
		echo(true)
		fmt.Println()
	}()
	return p.line()
}

// echo turns showing what is typed in the terminal on or off.
func echo(on bool) {
	mode := "-echo"
	if on {
		mode = "echo"
	}
	cmd := exec.Command("stty", mode)
	cmd.Stdin = os.Stdin
	cmd.Run()
}
