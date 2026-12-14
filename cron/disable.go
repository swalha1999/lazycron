package cron

import "strings"

const disabledPrefix = "#DISABLED "

// DisableJobLine returns content with "#DISABLED " prefixed to the schedule
// line after the name comment whose @id is exactly id, and whether that job
// was found. Every other line is left byte-for-byte unchanged, so jobs keep
// the runner they were written with. It is the Go twin of record.sh's
// disable_job: the id is matched like extractID, so "fix" never matches
// "fix-agent". A job that is already disabled is found and left as is.
func DisableJobLine(content, id string) (string, bool) {
	lines := strings.Split(content, "\n")
	found := false
	for i := 0; i+1 < len(lines); i++ {
		if nameCommentID(lines[i]) != id || !isJobLine(lines[i+1]) {
			continue
		}
		found = true
		if !strings.HasPrefix(lines[i+1], disabledPrefix) {
			lines[i+1] = disabledPrefix + lines[i+1]
		}
		i++
	}
	return strings.Join(lines, "\n"), found
}

// nameCommentID returns the @id of a lazycron name comment, or "".
func nameCommentID(line string) string {
	if !strings.HasPrefix(line, "#") || strings.HasPrefix(line, disabledPrefix) {
		return ""
	}
	_, id := extractID(line)
	return id
}

// isJobLine reports whether line can be the schedule line under a name
// comment: an enabled entry or a #DISABLED one, never a blank or comment.
func isJobLine(line string) bool {
	if strings.TrimSpace(line) == "" {
		return false
	}
	return !strings.HasPrefix(line, "#") || strings.HasPrefix(line, disabledPrefix)
}
