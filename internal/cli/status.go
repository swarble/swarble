package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"runtime"
	"time"
)

// state is what Swarble says before anyone signs in (GET /api/state).
type state struct {
	SetupNeeded bool   `json:"setup_needed"`
	Company     string `json:"company"`
}

// ping asks the Swarble of c how it is, and reports whether it answered.
func ping(c Config, timeout time.Duration) (state, bool) {
	var st state
	client := &http.Client{Timeout: timeout}
	res, err := client.Get(c.url() + "/api/state")
	if err != nil {
		return st, false
	}
	defer res.Body.Close()
	return st, res.StatusCode == http.StatusOK && json.NewDecoder(res.Body).Decode(&st) == nil
}

// waitUp waits for the Swarble of c to answer, for up to wait.
func waitUp(c Config, wait time.Duration) (state, error) {
	deadline := time.Now().Add(wait)
	for {
		if st, ok := ping(c, time.Second); ok {
			return st, nil
		}
		if time.Now().After(deadline) {
			return state{}, fmt.Errorf("Swarble doesn't answer at %s: swarble logs says why", c.url())
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func statusCmd(b Build, args []string) error {
	fs := flags("status", "Usage: swarble status\n\nSays whether Swarble runs, where, whether it is set up, and where it keeps its data.")
	if err := noArgs(fs, args); err != nil {
		return err
	}
	c, err := loadConfig()
	if err != nil {
		return err
	}
	svc, _ := newService()
	st, up := ping(c, 2*time.Second)
	fmt.Printf("Swarble %s\n\n", b.Version)
	switch {
	case up && svc != nil && svc.pid() > 0:
		fmt.Printf("Running at %s, as a background service (process %d).\n", c.url(), svc.pid())
	case up:
		fmt.Printf("Running at %s.\n", c.url())
	case svc != nil && svc.installed():
		fmt.Printf("Not running. Its background service is installed: swarble start starts it.\n")
	default:
		fmt.Printf("Not running. swarble install runs it in the background; swarble serve, in this terminal.\n")
	}
	if up {
		if st.SetupNeeded {
			fmt.Println("Not set up yet: swarble setup, or open it and set it up there.")
		} else {
			fmt.Printf("Set up for %s.\n", st.Company)
		}
	}
	fmt.Printf("\nData folder  %s\nFiles        %s\nSettings     %s\n", c.dataDir(), c.filesDir(), configPath())
	if svc != nil && svc.installed() {
		fmt.Printf("Service      %s\nLog          %s\n", svc.file(), svc.logFile())
	}
	return nil
}

func openCmd(b Build, args []string) error {
	fs := flags("open", "Usage: swarble open\n\nOpens Swarble in the browser. If it isn't running, it starts its background service first, installing it on a Mac.")
	if err := noArgs(fs, args); err != nil {
		return err
	}
	c, err := loadConfig()
	if err != nil {
		return err
	}
	if _, up := ping(c, 2*time.Second); !up {
		svc, err := newService()
		switch {
		case err != nil:
			return fmt.Errorf("Swarble doesn't answer at %s: run it with swarble serve", c.url())
		case svc.installed():
			fmt.Println("Starting Swarble…")
			if err := svc.start(); err != nil {
				return err
			}
			if _, err := waitUp(c, 20*time.Second); err != nil {
				return err
			}
		case runtime.GOOS == "darwin":
			fmt.Println("Swarble isn't installed yet: installing it as a background service first.")
			return install(b, c, false, true)
		default:
			return fmt.Errorf("Swarble doesn't answer at %s: start it with sudo swarble start, or run it with swarble serve", c.url())
		}
	}
	return openBrowser(c.url())
}

// openBrowser opens url in the browser of this computer.
func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Run(); err != nil {
		return errors.New("open " + url + " in your browser: this computer has no browser to open it in")
	}
	fmt.Printf("Opened %s in your browser.\n", url)
	return nil
}
