package cron

import "strings"

// ForeignLines returns the nonblank lines of crontab content that are not
// lazycron jobs (env assignments like MAILTO=, @reboot/@daily entries,
// unrelated comments), verbatim and in their original order.
func ForeignLines(existing string) []string {
	var lines []string
	for _, entry := range parseCrontab(existing, ScriptsDir()) {
		if entry.job.ID == "" && strings.TrimSpace(entry.text) != "" {
			lines = append(lines, entry.text)
		}
	}
	return lines
}

// KeepForeignLines replaces existing jobs in place by ID, keeping foreign
// lines in their original sections. New jobs inherit the last section's
// environment. jobsContent is formatted by FormatCrontab or FormatCrontabFor.
func KeepForeignLines(existing, jobsContent string) string {
	if existing == "" {
		return jobsContent
	}
	// Reserve a slot for each existing job. Leave deleted jobs' slots empty.
	slots := make(map[string][]int)
	var parts []string
	for _, entry := range parseCrontab(existing, ScriptsDir()) {
		if id := entry.job.ID; id != "" {
			slots[id] = append(slots[id], len(parts))
			parts = append(parts, "")
		} else {
			parts = append(parts, entry.text+"\n")
		}
	}
	// The final newline from FormatCrontab isn't a blank line to append
	// when the job list is empty.
	for _, entry := range parseCrontab(strings.TrimSuffix(jobsContent, "\n"), ScriptsDir()) {
		id := entry.job.ID
		if positions := slots[id]; len(positions) != 0 {
			parts[positions[0]] = entry.text + "\n"
			slots[id] = positions[1:]
		} else {
			parts = append(parts, entry.text+"\n")
		}
	}
	if content := strings.Join(parts, ""); content != "" {
		return content
	}
	return jobsContent // Preserve the formatter's empty crontab.
}
