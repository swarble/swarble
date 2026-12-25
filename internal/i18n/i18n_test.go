package i18n

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var catalogFlag = flag.String("catalog", "", "start or update the catalog of this language, locales/<code>.json, with every message the code writes")

// passers are the functions that take a message, by name, and the place of
// its format among their arguments.
var passers = map[string]int{
	"i18n.Sprintf":  1,
	"i18n.Errorf":   0,
	"i18n.Mark":     0, // text kept as data, said later with Say
	"i18n.Phrase":   0, // a word a message takes as an argument
	"writeError":    2, // internal/server
	"module.Error":  2, // internal/module, for the modules
	"module.Errorf": 0,
	"sayf":          0, // modules/projects
}

// roots are the folders, from this one, whose code writes messages.
var roots = []string{"../../internal", "../../modules"}

// messages returns every message the code writes, with where it first
// writes it, and the calls that pass on one that isn't written out.
func messages(t *testing.T) (map[string]string, []string) {
	t.Helper()
	found := map[string]string{}
	var unwritten []string
	fset := token.NewFileSet()
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				at, ok := passers[callee(call.Fun)]
				if !ok || len(call.Args) <= at {
					return true
				}
				where := fset.Position(call.Pos()).String()
				switch arg := call.Args[at].(type) {
				case *ast.Ident:
					if arg.Name == "format" {
						return true // a function that passes its own message on
					}
				}
				if s, ok := literal(call.Args[at]); ok {
					if _, seen := found[s]; !seen {
						found[s] = where
					}
					return true
				}
				unwritten = append(unwritten, where)
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return found, unwritten
}

// callee names the function a call calls: writeError, or i18n.Errorf.
func callee(fun ast.Expr) string {
	switch f := fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		if x, ok := f.X.(*ast.Ident); ok {
			return x.Name + "." + f.Sel.Name
		}
	}
	return ""
}

// literal returns the string e writes out: a literal, or literals joined.
func literal(e ast.Expr) (string, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		if e.Kind == token.STRING {
			s, err := strconv.Unquote(e.Value)
			return s, err == nil
		}
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			a, ok1 := literal(e.X)
			b, ok2 := literal(e.Y)
			return a + b, ok1 && ok2
		}
	case *ast.ParenExpr:
		return literal(e.X)
	}
	return "", false
}

// verbs lists the verbs of format, without their places, sorted.
func verbs(format string) []string {
	var list []string
	for _, v := range verb.FindAllString(format, -1) {
		if v != "%%" {
			list = append(list, regexp.MustCompile(`\[\d+\]`).ReplaceAllString(v, ""))
		}
	}
	slices.Sort(list)
	return list
}

// TestCatalogs checks that every message the code writes is written out,
// so that it can be listed, and that each language's catalog has them all,
// in its words, with the same verbs, and no others.
func TestCatalogs(t *testing.T) {
	found, unwritten := messages(t)
	for _, where := range unwritten {
		t.Errorf("%s: a message must be written out in the code, as a literal string, for the catalogs to have it", where)
	}
	if len(found) < 100 {
		t.Fatalf("found only %d messages: does the test still find the calls that write them?", len(found))
	}

	if code := *catalogFlag; code != "" {
		writeCatalog(t, code, found)
	}
	for code, catalog := range catalogs {
		for msg, where := range found {
			s, ok := catalog[msg]
			switch {
			case !ok || s == "":
				t.Errorf("locales/%s.json lacks %q (%s)", code, msg, where)
			case !slices.Equal(verbs(s), verbs(msg)):
				t.Errorf("locales/%s.json: %q has the verbs %v, not those of %q, %v", code, s, verbs(s), msg, verbs(msg))
			}
		}
		for msg := range catalog {
			if _, ok := found[msg]; !ok {
				t.Errorf("locales/%s.json has %q, which the code no longer writes", code, msg)
			}
		}
	}
}

// writeCatalog starts or updates the catalog of language code with the
// messages found: those it has keep their words, the others are empty.
func writeCatalog(t *testing.T, code string, found map[string]string) {
	t.Helper()
	if !regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`).MatchString(code) {
		t.Fatalf("-catalog %q: give a language's code, such as tr or pt-BR", code)
	}
	if code == "en" {
		t.Fatal("-catalog en: English is the code's own words, and needs no catalog")
	}
	file := filepath.Join("locales", code+".json")
	had := map[string]string{}
	if data, err := os.ReadFile(file); err == nil {
		if err := json.Unmarshal(data, &had); err != nil {
			t.Fatal(err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	catalog := map[string]string{}
	for _, msg := range slices.Sorted(maps.Keys(found)) {
		catalog[msg] = had[msg]
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(catalog); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	catalogs[code] = catalog
	t.Logf("wrote %s: %d messages, %d of them to write", file, len(catalog), len(catalog)-len(had))
}

func TestSprintf(t *testing.T) {
	catalogs["xx"] = map[string]string{
		"Type the company's name, %s, to confirm.": "To confirm, type %s: the company's name.",
		"%[1]s refused the key (%[2]s).":           "The key: %[2]s, said %[1]s.",
	}
	defer delete(catalogs, "xx")
	for _, tc := range []struct{ lang, format, want string }{
		{"en", "Type the company's name, %s, to confirm.", "Type the company's name, Acme, to confirm."},
		{"xx", "Type the company's name, %s, to confirm.", "To confirm, type Acme: the company's name."},
		{"xx", "%[1]s refused the key (%[2]s).", "The key: invalid, said Anthropic."},
		{"xx", "A message it lacks.", "A message it lacks."},
		{"yy", "Type the company's name, %s, to confirm.", "Type the company's name, Acme, to confirm."},
	} {
		args := []any{"Acme"}
		if strings.Contains(tc.format, "refused") {
			args = []any{"Anthropic", "invalid"}
		}
		if strings.Contains(tc.format, "lacks") {
			args = nil
		}
		if got := Sprintf(tc.lang, tc.format, args...); got != tc.want {
			t.Errorf("Sprintf(%q, %q) = %q, want %q", tc.lang, tc.format, got, tc.want)
		}
	}
	if got := Sprintf("en", "Done: 100%"); got != "Done: 100%" {
		t.Errorf("a message without args: %q", got)
	}

	err := Errorf("Type the company's name, %s, to confirm.", "Acme")
	if err.Error() != "Type the company's name, Acme, to confirm." || Text("xx", err) != "To confirm, type Acme: the company's name." {
		t.Errorf("Errorf: %q, %q", err.Error(), Text("xx", err))
	}
	if got := Text("xx", errors.New("disk full")); got != "disk full" {
		t.Errorf("Text of another error: %q", got)
	}

	// A message wraps the errors of its %w verbs, and says a message among
	// its args in the same language.
	full := errors.New("disk full")
	err = Errorf("%[1]s refused the key (%[2]s).", "Anthropic", Errorf("Type the company's name, %s, to confirm.", "Acme"))
	if got := Text("xx", err); got != "The key: To confirm, type Acme: the company's name., said Anthropic." {
		t.Errorf("a message in a message: %q", got)
	}
	err = Errorf("Couldn’t save %s: %w", "notes.md", full)
	if !errors.Is(err, full) || err.Error() != "Couldn’t save notes.md: disk full" {
		t.Errorf("a message wrapping an error: %q, errors.Is %v", err.Error(), errors.Is(err, full))
	}

	if Mark("Your API token") != "Your API token" || Say("en", "Your API token") != "Your API token" || Say("xx", "Acme Jira") != "Acme Jira" {
		t.Error("Mark and Say change text they have no words for")
	}
	catalogs["xx"]["Your API token"] = "The token of yours"
	if got := Say("xx", Mark("Your API token")); got != "The token of yours" {
		t.Errorf("Say: %q", got)
	}

	// A phrase given as an argument is said in the message's language.
	catalogs["xx"]["The budget for %s is used up."] = "%s: no budget left."
	catalogs["xx"]["May"] = "Mai"
	err = Errorf("The budget for %s is used up.", Phrase("May"))
	if err.Error() != "The budget for May is used up." || Text("xx", err) != "Mai: no budget left." {
		t.Errorf("a phrase as an argument: %q, %q", err.Error(), Text("xx", err))
	}
}
