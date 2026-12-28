package backend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swalha1999/lazycron/cron"
)

func TestPercentInFileAndRemoteJobs(t *testing.T) {
	tab := filepath.Join(t.TempDir(), "tab")
	const original = "# Disk 80% full\n0 * * * * date '+\\%Y'\n"
	if err := os.WriteFile(tab, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	fb := NewFileBackend(tab, t.TempDir())
	jobs, err := fb.ReadJobs()
	if err != nil || len(jobs) != 1 {
		t.Fatalf("read: %v, %v", jobs, err)
	}

	// A command entered through lazycron is already shell text.
	const literal = "echo '10\\% of 50%'"
	jobs = append(jobs, cron.Job{ID: "new", Name: "new", Schedule: "* * * * *", Command: literal, Enabled: true})
	if err := fb.WriteJobs(jobs); err != nil {
		t.Fatal(err)
	}
	got, err := fb.ReadJobs()
	if err != nil || len(got) != 2 || got[0].Command != "date '+%Y'" || got[1].Command != literal {
		t.Fatalf("after rewrite: %v, %v", got, err)
	}

	for _, runner := range []string{"plain", "herdr"} {
		content := remoteCrontab(original, got, runner, "/home/srv")
		if !strings.HasPrefix(content, "# Disk 80% full ") || !strings.Contains(content, "\\%") {
			t.Errorf("%s: expected escaped name only in the command:\n%s", runner, content)
		}
	}
}
