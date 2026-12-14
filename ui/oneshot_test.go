package ui

import (
	"testing"

	"github.com/swalha1999/lazycron/backend"
	"github.com/swalha1999/lazycron/cron"
	"github.com/swalha1999/lazycron/history"
)

// writeRecorder is a backend whose crontab holds jobs and that records
// WriteJobs calls.
type writeRecorder struct {
	backend.Backend
	jobs   []cron.Job
	writes [][]cron.Job
}

func (w *writeRecorder) ReadJobs() ([]cron.Job, error) {
	return append([]cron.Job(nil), w.jobs...), nil
}

func (w *writeRecorder) WriteJobs(jobs []cron.Job) error {
	w.writes = append(w.writes, jobs)
	return nil
}

// deployJob is an enabled one-shot due at 09:00 on 1 December.
func deployJob() cron.Job {
	return cron.Job{ID: "deploy", Name: "deploy", Schedule: "0 9 1 12 *", OneShot: true, Enabled: true}
}

func cronEntry(startedAt string) history.Entry {
	return history.Entry{JobID: "deploy", JobName: "deploy", Trigger: "cron", StartedAt: startedAt, Timestamp: startedAt}
}

func legacyEntry(finishedAt string) history.Entry {
	return history.Entry{JobID: "deploy", JobName: "deploy", Timestamp: finishedAt}
}

func TestOneShotConsumed(t *testing.T) {
	cases := []struct {
		name  string
		entry history.Entry
		want  bool
	}{
		{"manual run before the date", history.Entry{JobID: "deploy", Trigger: "manual", StartedAt: "2026-11-30T10:00:00+02:00"}, false},
		{"manual run at the scheduled minute", history.Entry{JobID: "deploy", Trigger: "manual", StartedAt: "2026-12-01T09:00:00+02:00"}, false},
		{"cron run at the scheduled minute", cronEntry("2026-12-01T09:00:02+02:00"), true},
		{"cron run starting just after the minute", cronEntry("2026-12-01T09:01:10+02:00"), true},
		{"cron run of an older schedule", cronEntry("2026-11-20T14:30:00+02:00"), false},
		{"cron run without a start time", history.Entry{JobID: "deploy", Trigger: "cron"}, true},
		{"legacy run finishing after the minute", legacyEntry("2026-12-01T11:45:00+02:00"), true},
		{"legacy run of an older schedule", legacyEntry("2026-11-20T14:30:05+02:00"), false},
		{"legacy run with a bad time", legacyEntry("yesterday"), true},
		{"legacy entry matched by name", history.Entry{JobName: "deploy", Timestamp: "2026-12-01T09:00:05+02:00"}, true},
		{"run of another job", history.Entry{JobID: "other", Trigger: "cron", StartedAt: "2026-12-01T09:00:00+02:00"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := oneShotConsumed(deployJob(), []history.Entry{tc.entry}); got != tc.want {
				t.Errorf("oneShotConsumed = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestOneShotConsumedReadsTimeInRecordedZone(t *testing.T) {
	// The same instant, recorded by a cron running in UTC: 07:00 there is
	// not the 09:00 the schedule fires at.
	if oneShotConsumed(deployJob(), []history.Entry{cronEntry("2026-12-01T07:00:00Z")}) {
		t.Fatal("07:00Z should not match a 09:00 schedule")
	}
	if !oneShotConsumed(deployJob(), []history.Entry{cronEntry("2026-12-01T09:00:00Z")}) {
		t.Fatal("09:00Z should match a 09:00 schedule")
	}
}

func TestOneShotConsumedReboot(t *testing.T) {
	job := deployJob()
	job.Schedule = "@reboot"
	if !oneShotConsumed(job, []history.Entry{cronEntry("2026-11-20T14:30:00+02:00")}) {
		t.Fatal("a cron run of an @reboot one-shot should consume it")
	}
}

func TestOneShotConsumedIgnoresRecurringJobs(t *testing.T) {
	job := deployJob()
	job.OneShot = false
	if oneShotConsumed(job, []history.Entry{cronEntry("2026-12-01T09:00:00+02:00")}) {
		t.Fatal("recurring jobs are never consumed")
	}
}

func runDisable(t *testing.T, jobs []cron.Job, hist []history.Entry) (disableCompletedOneShotsMsg, *writeRecorder) {
	t.Helper()
	b := &writeRecorder{jobs: jobs}
	msg := disableCompletedOneShots(b, hist)().(disableCompletedOneShotsMsg)
	return msg, b
}

func TestDisableCompletedOneShotsKeepsManuallyRunJob(t *testing.T) {
	hist := []history.Entry{{JobID: "deploy", Trigger: "manual", StartedAt: "2026-11-30T10:00:00+02:00"}}
	msg, b := runDisable(t, []cron.Job{deployJob()}, hist)
	if msg.disabled != 0 || len(b.writes) != 0 {
		t.Fatalf("manual run disabled the job: disabled=%d writes=%d", msg.disabled, len(b.writes))
	}
}

func TestDisableCompletedOneShotsKeepsReArmedJob(t *testing.T) {
	// The job ran on 20 November and was re-armed for 1 December.
	for _, e := range []history.Entry{cronEntry("2026-11-20T14:30:00+02:00"), legacyEntry("2026-11-20T14:30:05+02:00")} {
		msg, b := runDisable(t, []cron.Job{deployJob()}, []history.Entry{e})
		if msg.disabled != 0 || len(b.writes) != 0 {
			t.Fatalf("re-armed job disabled by its old run (%+v)", e)
		}
	}
}

func TestDisableCompletedOneShotsDisablesScheduledRun(t *testing.T) {
	recurring := cron.Job{ID: "backup", Schedule: "0 9 * * *", Enabled: true}
	jobs := []cron.Job{deployJob(), recurring}
	hist := []history.Entry{cronEntry("2026-12-01T09:00:01+02:00"), {JobID: "backup", Trigger: "cron", StartedAt: "2026-12-01T09:00:01+02:00"}}
	msg, b := runDisable(t, jobs, hist)
	if msg.disabled != 1 || len(b.writes) != 1 {
		t.Fatalf("disabled=%d writes=%d, want 1 and 1", msg.disabled, len(b.writes))
	}
	if b.writes[0][0].Enabled || !b.writes[0][1].Enabled {
		t.Fatalf("written jobs = %+v, want only deploy disabled", b.writes[0])
	}
	if !jobs[0].Enabled {
		t.Fatal("the jobs as read were mutated in place")
	}
}
