package cron

import (
	"reflect"
	"strings"
	"testing"
)

// userCrontab is a hand-written crontab with lines lazycron does not manage.
const userCrontab = "MAILTO=me@example.com\n" +
	"PATH=/usr/local/bin:/usr/bin:/bin\n" +
	"CRON_TZ = Europe/Berlin\n" +
	"# my backup\n" +
	"0 2 * * * /usr/local/bin/backup.sh\n" +
	"@reboot /home/u/start-agent.sh\n" +
	"@daily /usr/bin/find /tmp -mtime +7 -delete\n" +
	"# old job, kept for reference\n" +
	"\n" +
	"#0 3 * * * /usr/bin/legacy\n"

var userForeign = []string{
	"MAILTO=me@example.com",
	"PATH=/usr/local/bin:/usr/bin:/bin",
	"CRON_TZ = Europe/Berlin",
	"@reboot /home/u/start-agent.sh",
	"@daily /usr/bin/find /tmp -mtime +7 -delete",
	"# old job, kept for reference",
	"#0 3 * * * /usr/bin/legacy",
}

func TestParseKeepsOnlyRealJobs(t *testing.T) {
	withFakeScriptsDir(t)
	jobs := Parse(userCrontab)
	if len(jobs) != 1 {
		t.Fatalf("got %d jobs, want only the backup job: %+v", len(jobs), jobs)
	}
	if j := jobs[0]; j.Name != "my backup" || j.Schedule != "0 2 * * *" || j.Command != "/usr/local/bin/backup.sh" {
		t.Errorf("backup job = %+v", j)
	}
}

func TestForeignLinesVerbatimInOrder(t *testing.T) {
	withFakeScriptsDir(t)
	if got := ForeignLines(userCrontab); !reflect.DeepEqual(got, userForeign) {
		t.Errorf("ForeignLines =\n%q\nwant\n%q", got, userForeign)
	}
}

func TestSpecialScheduleLinesAreNotJobs(t *testing.T) {
	withFakeScriptsDir(t)
	for _, line := range []string{
		"@reboot /start.sh",
		"@hourly a b c d e f g",
		"#DISABLED @weekly /usr/bin/find /tmp -mtime +7 -delete",
		"PATH=/a /b /c /d /e /f",
	} {
		if jobs := Parse(line); len(jobs) != 0 {
			t.Errorf("Parse(%q) = %+v, want no jobs", line, jobs)
		}
		if got := ForeignLines(line); !reflect.DeepEqual(got, []string{line}) {
			t.Errorf("ForeignLines(%q) = %q", line, got)
		}
	}
}

func TestKeepForeignLinesRoundTrip(t *testing.T) {
	withFakeScriptsDir(t)
	formatted := FormatCrontab(Parse(userCrontab))
	first := KeepForeignLines(userCrontab, formatted)
	want := strings.Replace(userCrontab, "# my backup\n0 2 * * * /usr/local/bin/backup.sh\n", formatted, 1)
	if first != want {
		t.Errorf("foreign lines must stay in place byte-for-byte:\n%s", first)
	}
	second := KeepForeignLines(first, FormatCrontab(Parse(first)))
	if second != first {
		t.Errorf("rewriting must be stable, got\n%s\nwant\n%s", second, first)
	}
}

func TestWriteCrontabKeepsEnvironmentSections(t *testing.T) {
	withFakeScriptsDir(t)
	const first = "CRON_TZ=America/New_York\nMAILTO=ops@example.com\n"
	const next = "\nCRON_TZ=Asia/Tokyo\nMAILTO=tokyo@example.com\n"
	const last = "  PATH=/opt/bin:/bin  \n"
	tab := first + "# market open\n30 9 * * 1-5 /open\n" +
		"0 10 * * * /obsolete\n" + next + "0 9 * * 1-5 /tokyo\n" + last
	withFakeCrontab(t, func(stdin string, args ...string) (string, error) {
		if args[0] == "-l" {
			return tab, nil
		}
		tab = stdin
		return "", nil
	})
	jobs := Parse(tab)
	jobs[0].Name = "market=ny" // Still a job label when the first word contains "=".
	jobs[2].Enabled = false
	added := Job{ID: "abc12345", Name: "new", Schedule: "* * * * *", Command: "true", Enabled: true}
	// The caller's order must not move a job into a different environment.
	if err := WriteCrontab([]Job{added, jobs[2], jobs[0]}); err != nil {
		t.Fatal(err)
	}
	want := first + jobs[0].CrontabLine() + "\n" + next + jobs[2].CrontabLine() + "\n" + last + added.CrontabLine() + "\n"
	if tab != want {
		t.Fatalf("got:\n%s\nwant:\n%s", tab, want)
	}
	if err := WriteCrontab(Parse(tab)); err != nil {
		t.Fatal(err)
	}
	if tab != want {
		t.Fatalf("second write changed the crontab:\n%s", tab)
	}
}

func TestKeepForeignLinesAfterDeletingLastJob(t *testing.T) {
	const job = "0 9 * * * /open\n"
	for _, tc := range []struct{ existing, want string }{
		{job, FormatCrontab(nil)},
		{"MAILTO=ops\n" + job + "MAILTO=admin\n", "MAILTO=ops\nMAILTO=admin\n"},
	} {
		got := KeepForeignLines(tc.existing, FormatCrontab(nil))
		if got != tc.want || KeepForeignLines(got, FormatCrontab(nil)) != got {
			t.Errorf("deleting the last job from %q gave %q, want stable %q", tc.existing, got, tc.want)
		}
	}
}

func TestKeepForeignLinesNoneLeavesContent(t *testing.T) {
	withFakeScriptsDir(t)
	content := FormatCrontab([]Job{{ID: "abc12345", Name: "j", Schedule: "* * * * *", Command: "echo", Enabled: true}})
	if got := KeepForeignLines(content, content); got != content {
		t.Errorf("lazycron-only crontab changed:\n%s", got)
	}
}

func TestWriteCrontabKeepsForeignLines(t *testing.T) {
	withFakeScriptsDir(t)
	var written string
	withFakeCrontab(t, func(stdin string, args ...string) (string, error) {
		if args[0] == "-l" {
			return userCrontab, nil
		}
		written = stdin
		return "", nil
	})
	if err := WriteCrontab(Parse(userCrontab)); err != nil {
		t.Fatalf("WriteCrontab: %v", err)
	}
	for _, line := range userForeign {
		if !strings.Contains(written, line+"\n") {
			t.Errorf("written crontab lost %q:\n%s", line, written)
		}
	}
}
