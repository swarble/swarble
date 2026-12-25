package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// setupCmd sets up a new Swarble from the terminal, as its setup page does:
// the company's name and language, and the owner's name, email and
// password. It asks for what its flags don't give.
func setupCmd(b Build, args []string) error {
	c, err := loadConfig()
	if err != nil {
		return err
	}
	var company, language, name, email string
	fs := flags("setup", "Usage: swarble setup [flags]\n\nSets up a new Swarble: the company's name and language, and you, its owner. It asks for what the flags don't give, and always for the password.")
	fs.StringVar(&company, "company", "", "the company's name")
	fs.StringVar(&language, "language", "", "the company's language, which Swarble's screens are in and agents write in: "+languageCodes())
	fs.StringVar(&name, "name", "", "your name")
	fs.StringVar(&email, "email", "", "your email, which you sign in with")
	c.addFlags(fs, "data", "files")
	if err := noArgs(fs, args); err != nil {
		return err
	}
	return setup(b, c, company, language, name, email)
}

// setup sets up the Swarble of c, asking for what isn't given.
func setup(b Build, c Config, company, language, name, email string) error {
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

	if _, ok := models.LanguageOf(language); language != "" && !ok {
		return fmt.Errorf("--language: %q isn't one of Swarble's languages: %s", language, languageCodes())
	}
	in := newPrompter()
	fmt.Println("Set up Swarble: the company's name and language, and you, its owner.")
	company = in.ask("The company's name", company, func(v string) error {
		if v == "" || len(v) > models.MaxCompany {
			return errors.New("write the company's name, in at most 100 characters")
		}
		return nil
	})
	language = in.choose("The company's language", language, languageChoices())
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

	u, err := st.Setup(ctx, company, language, models.User{Name: name, Email: email}, password)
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
	return &prompter{r: bufio.NewReader(os.Stdin), terminal: isTerminal(os.Stdin)}
}

// isTerminal reports whether f is a terminal: a character device, but not
// /dev/null, which a program started with nothing to read from has, such as
// Swarble for Mac's swarble install.
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(info, null)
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

// choice is an answer a question takes: what is typed (its value, or any
// of its names, in any case), and how the question shows it.
type choice struct {
	value string
	label string
	names []string
}

// choose asks for one of choices, unless given is one already, until the
// answer is one: its value, or any of its names, in any case. The first is
// the answer when nothing is typed; with one choice only, it says it and
// asks nothing.
func (p *prompter) choose(label, given string, choices []choice) string {
	find := func(v string) (string, bool) {
		for _, c := range choices {
			if strings.EqualFold(v, c.value) || slices.ContainsFunc(c.names, func(n string) bool { return strings.EqualFold(v, n) }) {
				return c.value, true
			}
		}
		return "", false
	}
	v := strings.TrimSpace(given)
	if v == "" && len(choices) == 1 {
		fmt.Printf("%s: %s\n", label, choices[0].label)
		return choices[0].value
	}
	for p.err == nil {
		if v == "" {
			fmt.Printf("%s (%s) [%s]: ", label, choiceList(choices), choices[0].value)
			if v = p.line(); v == "" && p.err == nil {
				return choices[0].value
			}
		}
		if found, ok := find(v); ok {
			return found
		}
		if !p.terminal {
			p.err = fmt.Errorf("%s: there is no %q, only %s", strings.ToLower(label[:1])+label[1:], v, choiceList(choices))
			break
		}
		fmt.Println("  Type one of " + choiceList(choices) + ".")
		v = ""
	}
	return ""
}

// choiceList says choices as a question lists them: "en (English), tr (Türkçe)".
func choiceList(choices []choice) string {
	list := make([]string, len(choices))
	for i, c := range choices {
		list[i] = c.value + " (" + c.label + ")"
	}
	return strings.Join(list, ", ")
}

// languageChoices are Swarble's languages, as setup asks for one.
func languageChoices() []choice {
	choices := make([]choice, len(models.Languages))
	for i, l := range models.Languages {
		choices[i] = choice{value: l.Code, label: l.Native, names: []string{l.Name, l.Native}}
	}
	return choices
}

// languageCodes lists Swarble's languages, as setup's help says them.
func languageCodes() string { return choiceList(languageChoices()) }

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
