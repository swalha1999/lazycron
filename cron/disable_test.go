package cron

import "testing"

const disableFixture = `SHELL=/bin/bash
# hand-written comment
*/5 * * * * echo hand-written
# Fix @id:fix-agent
0 * * * * '/home/u/.lazycron/bin/lazycron' exec 'fix-agent' --name 'Fix'
# Fix once @id:fix @once
0 9 1 1 * '/home/u/.lazycron/bin/lazycron' exec 'fix' --name 'Fix once' --once
# Plain @id:plain
0 0 * * * __lc_out=$({ bash '/home/u/.lazycron/scripts/plain.sh'; } 2>&1); '/home/u/.lazycron/bin/record' 'plain' 'Plain' "$?" "$__lc_out"
@reboot /usr/bin/foreign
`

func TestDisableJobLineOnlyTouchesThatJob(t *testing.T) {
	got, found := DisableJobLine(disableFixture, "fix")
	want := `SHELL=/bin/bash
# hand-written comment
*/5 * * * * echo hand-written
# Fix @id:fix-agent
0 * * * * '/home/u/.lazycron/bin/lazycron' exec 'fix-agent' --name 'Fix'
# Fix once @id:fix @once
#DISABLED 0 9 1 1 * '/home/u/.lazycron/bin/lazycron' exec 'fix' --name 'Fix once' --once
# Plain @id:plain
0 0 * * * __lc_out=$({ bash '/home/u/.lazycron/scripts/plain.sh'; } 2>&1); '/home/u/.lazycron/bin/record' 'plain' 'Plain' "$?" "$__lc_out"
@reboot /usr/bin/foreign
`
	if !found || got != want {
		t.Fatalf("found=%v, got:\n%s", found, got)
	}
}

func TestDisableJobLineExactIDMatch(t *testing.T) {
	for _, id := range []string{"fi", "fix-agen", "agent"} {
		if got, found := DisableJobLine(disableFixture, id); found || got != disableFixture {
			t.Errorf("id %q: found=%v, content changed=%v", id, found, got != disableFixture)
		}
	}
}

func TestDisableJobLineAlreadyDisabledIsUnchanged(t *testing.T) {
	once, _ := DisableJobLine(disableFixture, "fix")
	twice, found := DisableJobLine(once, "fix")
	if !found || twice != once {
		t.Fatalf("found=%v, second disable changed content:\n%s", found, twice)
	}
}

func TestDisableJobLineSkipsCommentWithoutJobLine(t *testing.T) {
	content := "# Orphan @id:orphan\n\n# note\n"
	if got, found := DisableJobLine(content, "orphan"); found || got != content {
		t.Fatalf("found=%v, got %q", found, got)
	}
}
