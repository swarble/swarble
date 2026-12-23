package models

import (
	"errors"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
)

// Schedule is what an agent does on its own, again and again: one of its
// skills, or a task (Prompt), run on a cron schedule in a time zone, such as
// "0 9 * * 1-5" in Europe/Istanbul for weekdays at 9:00, or "@every 30m".
// Each time it is due, Swarble queues a run of it, given by whoever made the
// schedule; a time that comes while its last run still goes is skipped.
type Schedule struct {
	ID            int64  `json:"id"`
	AgentID       string `json:"agent_id"`
	Skill         string `json:"skill"`           // the skill it runs; "" for a task
	Prompt        string `json:"prompt"`          // the task; for a skill, what the run is for, if anything
	Cron          string `json:"cron"`            // when: a cron expression of five fields, or @every, @daily and the like
	Timezone      string `json:"timezone"`        // the IANA time zone of its times, e.g. "Europe/Istanbul"; "" for this computer's
	Enabled       bool   `json:"enabled"`         // false while paused
	NextRunAt     int64  `json:"next_run_at"`     // when it runs next, Unix milliseconds; 0 while paused
	CreatedBy     int64  `json:"created_by"`      // who made it, and gives its runs
	CreatedByName string `json:"created_by_name"` // their name; "" if they are gone
	CreatedAt     int64  `json:"created_at"`
	UpdatedAt     int64  `json:"updated_at"`

	LastRun *Run `json:"last_run"` // its latest run, where listed; null if it has none
}

// cronParser reads the five fields of cron (minute, hour, day of the month,
// month, day of the week), and @every 30m, @daily, @hourly and the like.
var cronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

// Location returns the time zone of a schedule's times: this computer's
// for "".
func Location(timezone string) (*time.Location, error) {
	if timezone == "" {
		return time.Local, nil
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return nil, errors.New("There is no time zone " + timezone + ": write one like Europe/Istanbul.")
	}
	return loc, nil
}

// NextRun returns the first time after after that expr matches in
// timezone. Its error is written for the person who wrote the schedule.
func NextRun(expr, timezone string, after time.Time) (time.Time, error) {
	loc, err := Location(timezone)
	if err != nil {
		return time.Time{}, err
	}
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return time.Time{}, errors.New("Say when it runs.")
	}
	sched, err := cronParser.Parse(expr)
	if err != nil {
		return time.Time{}, errors.New("That isn't a schedule Swarble reads: " + err.Error() + ". Write five fields, like 0 9 * * 1-5.")
	}
	if every, ok := sched.(cron.ConstantDelaySchedule); ok && every.Delay < time.Minute {
		return time.Time{}, errors.New("A schedule runs once a minute at most.")
	}
	next := sched.Next(after.In(loc))
	if next.IsZero() {
		return time.Time{}, errors.New("That schedule never runs.")
	}
	return next, nil
}
