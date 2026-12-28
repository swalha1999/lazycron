package cron

import (
	"os/exec"
	"strings"
	"testing"
)

func TestHandwrittenPercent(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}
	for _, tc := range []struct{ line, want string }{
		{"echo '+\\%Y-\\%m-\\%d'", "+%Y-%m-%d\n"},
		{"cat%hello%world", "hello\nworld\n"},
		{"cat%one\\%two%%", "one%two\n\n"},
		{"cat%$HOME%quoted ' input", "$HOME\nquoted ' input\n"},
		{"cat%trailing%", "trailing\n"},
		{"cat%", ""},
		{"%ignored", ""},
		{"cat%\\", "\\"},
		{"read first; cat%first%second", "second\n"},
		{"cat # comment%word", "word\n"},
	} {
		t.Run(tc.line, func(t *testing.T) {
			jobs := Parse("0 * * * * " + tc.line)
			if len(jobs) != 1 {
				t.Fatalf("parsed %d jobs", len(jobs))
			}
			out, err := exec.Command("bash", "-c", jobs[0].Command).CombinedOutput()
			if err != nil || string(out) != tc.want {
				t.Errorf("got %q, %v, want %q", out, err, tc.want)
			}
		})
	}
}

func TestCronPercentName(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}
	t.Setenv("HOME", t.TempDir())
	writeExecutable(t, RecordBinPath(), "#!/bin/sh\nprintf '%s' \"$2\"\n")
	writeExecutable(t, LazycronBinPath(), "#!/bin/sh\nprintf '%s' \"$4\"\n")
	const name = "Disk 80% full: it's 10\\% more"
	jobs := Parse("# " + name + "\n0 * * * * true")
	writeExecutable(t, ScriptPath(jobs[0].ID), "true\n")
	for _, runner := range []string{"plain", "herdr"} {
		line := FormatCrontabFor(jobs, runner)
		comment, job, _ := strings.Cut(line, "\n")
		if !strings.HasPrefix(comment, "# "+name+" ") {
			t.Fatalf("%s: comment changed: %s", runner, comment)
		}
		_, raw, ok := splitCronLine(job)
		if !ok {
			t.Fatalf("%s: invalid job %q", runner, job)
		}
		out, err := exec.Command("sh", "-c", decodeCronCommand(raw)).CombinedOutput()
		if err != nil || string(out) != name {
			t.Errorf("%s: got %q, %v, want %q", runner, out, err, name)
		}
	}
}
