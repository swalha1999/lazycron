package ui

import (
	"strings"
	"time"

	"github.com/swalha1999/lazycron/cron"
	"github.com/swalha1999/lazycron/history"
	"github.com/swalha1999/lazycron/runner"
)

const (
	// cronStartSlack is how long after its scheduled minute a cron run may
	// record its start and still count as that minute's run.
	cronStartSlack = time.Minute
	// legacyRunWindow bounds how long a run recorded by the shell record
	// script (finish time only) may have taken after its scheduled minute.
	legacyRunWindow = 24 * time.Hour
)

// oneShotConsumed reports whether a scheduled run in hist has used up the
// one-shot job. Manual runs never consume it. Other runs only do when the
// job's current schedule fired shortly before them, so a one-shot re-armed
// for a new time is not disabled again by the run of its old time.
func oneShotConsumed(job cron.Job, hist []history.Entry) bool {
	if !job.OneShot {
		return false
	}
	for _, e := range hist {
		if entryJobKey(e) == job.ID && entryConsumes(job.Schedule, e) {
			return true
		}
	}
	return false
}

// entryJobKey is the job a history entry belongs to: its id, or its name
// for entries written before ids existed.
func entryJobKey(e history.Entry) string {
	if e.JobID != "" {
		return e.JobID
	}
	return e.JobName
}

// entryConsumes reports whether the run e is the scheduled run of schedule.
// Entries without a trigger come from the shell record script, which only
// cron runs use, and record their finish time rather than their start.
func entryConsumes(schedule string, e history.Entry) bool {
	switch e.Trigger {
	case runner.TriggerCron:
		return firedBefore(schedule, e.StartedAt, cronStartSlack)
	case "":
		return firedBefore(schedule, e.Timestamp, legacyRunWindow)
	default:
		return false
	}
}

// firedBefore reports whether schedule fired at a minute within window
// before the RFC3339 time at. Minutes are read in at's own zone, which is
// the zone cron ran in. When that can't be checked (@reboot-style
// schedules, a missing or bad time) any run counts, as before.
func firedBefore(schedule, at string, window time.Duration) bool {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil || len(strings.Fields(schedule)) != 5 {
		return true
	}
	earliest := t.Add(-window)
	for m := t.Truncate(time.Minute); !m.Before(earliest.Truncate(time.Minute)); m = m.Add(-time.Minute) {
		if cron.FiresAt(schedule, m) {
			return true
		}
	}
	return false
}
