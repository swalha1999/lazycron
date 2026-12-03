package cron

import "testing"

func parseIDs(t *testing.T, input string) []string {
	t.Helper()
	jobs := Parse(input)
	ids := make([]string, len(jobs))
	for i, j := range jobs {
		if j.ID == "" {
			t.Fatalf("job %d has no id", i)
		}
		ids[i] = j.ID
	}
	return ids
}

func assertSameIDs(t *testing.T, input string) []string {
	t.Helper()
	first, second := parseIDs(t, input), parseIDs(t, input)
	if len(first) != len(second) {
		t.Fatalf("job count changed: %d vs %d", len(first), len(second))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Errorf("job %d: id %q then %q", i, first[i], second[i])
		}
	}
	return first
}

func TestParse_UnmanagedLineIDIsStable(t *testing.T) {
	ids := assertSameIDs(t, "0 3 * * * /usr/bin/backup.sh\n#DISABLED 0 4 * * * echo off")
	if len(ids) != 2 || ids[0] == ids[1] {
		t.Fatalf("want two distinct ids, got %v", ids)
	}
	for _, id := range ids {
		if err := ValidateID(id); err != nil {
			t.Error(err)
		}
	}
}

func TestParse_NameCommentWithoutIDIsStable(t *testing.T) {
	ids := assertSameIDs(t, "# backup\n0 3 * * * /usr/bin/backup.sh")
	unnamed := parseIDs(t, "0 3 * * * /usr/bin/backup.sh")
	if ids[0] == unnamed[0] {
		t.Error("the name comment should be part of the id source")
	}
}

func TestParse_IdenticalUnmanagedLinesGetDistinctIDs(t *testing.T) {
	line := "*/5 * * * * echo tick"
	named := "# tick\n" + line
	ids := assertSameIDs(t, line+"\n"+line+"\n"+named+"\n"+named)
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			t.Fatalf("duplicate id %q in %v", id, ids)
		}
		seen[id] = true
	}
}

func TestParse_UnmanagedIDIgnoresOtherLines(t *testing.T) {
	line := "0 3 * * * /usr/bin/backup.sh"
	alone := parseIDs(t, line)
	withOthers := parseIDs(t, "# other @id:abc123\n* * * * * echo x\n"+line)
	if alone[0] != withOthers[1] {
		t.Errorf("id depends on surrounding lines: %q vs %q", alone[0], withOthers[1])
	}
}

func TestParse_ExplicitIDMarkerWins(t *testing.T) {
	ids := parseIDs(t, "# backup @id:my-backup\n0 3 * * * /usr/bin/backup.sh")
	if ids[0] != "my-backup" {
		t.Errorf("got %q, want my-backup", ids[0])
	}
}
