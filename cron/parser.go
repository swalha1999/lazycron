package cron

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/swalha1999/lazycron/config"
)

// Job represents a single cron job entry.
type Job struct {
	ID       string // unique identifier (auto-generated hex or user-provided slug)
	Name     string
	Schedule string
	Command  string
	Enabled  bool
	Wrapped  bool   // true if the raw command uses the current record wrapper format
	Tag      string // optional colored tag displayed after the name
	TagColor string // hex color for the tag, e.g. "#f38ba8"
	OneShot  bool   // true if this job should run once and then self-disable
	Project  string // optional project group for organizing jobs
	Runner   string // per-job runner override ("plain", "herdr"); "" uses DefaultRunner
	ExecLine bool   // parsed: the crontab line is a herdr exec line (not compared by DiffJob)
}

// NeedsRewrite reports whether writing the job back would change its line
// format: legacy wrapper, or exec/record line not matching its runner.
func (j Job) NeedsRewrite() bool {
	return !j.Wrapped || j.ExecLine != (j.EffectiveRunner() == config.RunnerHerdr)
}

// RecordBinPath returns the path to ~/.lazycron/bin/record.
func RecordBinPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".lazycron", "bin", "record")
}

// wrapPrefix is the start of the current record wrapper format.
const wrapPrefix = `__lc_out=$({ `

// wrapEndMarker separates the inner command from the exit-code capture.
const wrapEndMarker = `; } 2>&1); __lc_ec=$?;`

// WrapWithRecord wraps a command so its output and exit code are captured
// and piped through the record binary for history tracking.
// The id and name are single-quoted so the shell never expands $(...),
// backticks or $VAR in them.
func WrapWithRecord(command, jobID, jobName string) string {
	return fmt.Sprintf(`%s%s%s echo "$__lc_out" | %s %s %s "$__lc_ec"`,
		wrapPrefix, command, wrapEndMarker, RecordBinPath(), ShellQuote(jobID), ShellQuote(jobName))
}

// WrapWithRecordOnce wraps a command like WrapWithRecord but appends --once
// so the record script auto-disables the crontab entry after execution.
func WrapWithRecordOnce(command, jobID, jobName string) string {
	return WrapWithRecord(command, jobID, jobName) + " --once"
}

// StripRecord removes the record wrapper from a raw crontab command,
// returning the user's original command.
func StripRecord(command string) string {
	if isLegacyExecLine(command) {
		return StripRecord(execLineRecord(command))
	}

	// Current format: __lc_out=$({ cmd; } 2>&1); __lc_ec=$?; echo "$__lc_out" | record "name" "$__lc_ec"
	if strings.HasPrefix(command, wrapPrefix) {
		if endIdx := strings.Index(command, wrapEndMarker); endIdx != -1 {
			return strings.TrimSpace(command[len(wrapPrefix):endIdx])
		}
	}

	// Legacy format: { cmd; } 2>&1 | record "name"
	recPath := RecordBinPath()
	pipeIdx := strings.LastIndex(command, "| "+recPath+" ")
	if pipeIdx == -1 {
		return command
	}

	inner := strings.TrimSpace(command[:pipeIdx])

	// Strip tee if present (legacy): | tee -a logfile | record
	if teeIdx := strings.LastIndex(inner, "| tee -a "); teeIdx != -1 {
		inner = strings.TrimSpace(inner[:teeIdx])
	}

	// Strip { ...; } 2>&1 wrapper
	if strings.HasPrefix(inner, "{ ") && strings.HasSuffix(inner, "; } 2>&1") {
		inner = inner[len("{ ") : len(inner)-len("; } 2>&1")]
		inner = strings.TrimSpace(inner)
	}

	return inner
}

// IsCurrentFormat reports whether a raw crontab command uses the current
// line format: a clean exec line, or the record wrapper for plain jobs.
// Legacy exec lines (with the `||` fallback) and old wrappers are not.
func IsCurrentFormat(rawCommand string) bool {
	if IsExecLine(rawCommand) {
		return !isLegacyExecLine(rawCommand)
	}
	return strings.HasPrefix(rawCommand, wrapPrefix)
}

// jobCommand returns the job's command from a raw crontab command: the
// script reference for exec lines (scripts live in scriptsDir), the user's
// command for record-wrapped ones.
func jobCommand(rawCommand, scriptsDir string) string {
	if IsExecLine(rawCommand) && !isLegacyExecLine(rawCommand) {
		return execLineCommand(rawCommand, scriptsDir)
	}
	return StripRecord(rawCommand)
}

// CrontabLine returns the crontab representation of a job,
// including the name comment and optionally the disabled prefix.
func (j Job) CrontabLine() string {
	return j.CrontabLineFor(DefaultRunner)
}

// CrontabLineFor is CrontabLine for a crontab whose default runner is
// defaultRunner (a remote server can have its own).
func (j Job) CrontabLineFor(defaultRunner string) string {
	var b strings.Builder
	nameComment := j.Name + " @id:" + j.ID
	if j.Runner != "" {
		nameComment += runnerMarker + j.Runner
	}
	if j.OneShot {
		nameComment += " @once"
	}
	if j.Tag != "" {
		color := j.TagColor
		if color == "" {
			color = "#f38ba8"
		}
		nameComment += " [" + j.Tag + ":" + color + "]"
	}
	if j.Project != "" {
		nameComment += " {" + j.Project + "}"
	}
	fmt.Fprintf(&b, "# %s\n", nameComment)

	// bash, not sh: on macOS /bin/sh is bash in POSIX mode, where a parse
	// error in a sourced rc file (e.g. zsh-only syntax in ~/.zshrc) is fatal
	// and aborts the script before the user's command runs. Cron runs this
	// line directly, so the preamble's `2>/dev/null || true` cannot rescue
	// a POSIX-mode parse abort. The run engine (runner package) runs
	// scripts with bash for the same reason.
	var wrapped string
	switch {
	case j.runnerWith(defaultRunner) == config.RunnerHerdr:
		wrapped = ExecLine(j)
	case j.OneShot:
		wrapped = WrapWithRecordOnce("bash '"+ScriptPath(j.ID)+"'", j.ID, j.Name)
	default:
		wrapped = WrapWithRecord("bash '"+ScriptPath(j.ID)+"'", j.ID, j.Name)
	}
	if !j.Enabled {
		fmt.Fprintf(&b, "#DISABLED %s %s", j.Schedule, wrapped)
	} else {
		fmt.Fprintf(&b, "%s %s", j.Schedule, wrapped)
	}
	return b.String()
}

// Parse parses crontab -l output into a slice of Jobs.
func Parse(output string) []Job {
	return ParseIn(output, ScriptsDir())
}

// ParseIn is Parse for a crontab whose job scripts live in scriptsDir: a
// server's ~/.lazycron/scripts, or the directory beside a crontab file.
func ParseIn(output, scriptsDir string) []Job {
	var jobs []Job
	for _, entry := range parseCrontab(output, scriptsDir) {
		if entry.job.ID != "" {
			job := entry.job
			job.Command = resolveScript(job.Command)
			jobs = append(jobs, job)
		}
	}
	return jobs
}

// A crontabEntry holds one job (including its optional name comment) or
// one verbatim foreign line. Only ParseIn needs to read the job scripts.
type crontabEntry struct {
	text string
	job  Job // empty ID for a foreign line
}

func parseCrontab(output, scriptsDir string) []crontabEntry {
	if output == "" {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	var entries []crontabEntry
	autoIndex := 1
	ids := newStableIDs()

	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])

		// A name comment (# job-name [TAG:color]) names the job line after it.
		if isNameComment(line) && i+1 < len(lines) {
			next := strings.TrimSpace(lines[i+1])
			if job, ok := parseJobLine(next, "", scriptsDir); ok {
				job = applyNameComment(job, line)
				if job.ID == "" {
					job.ID = ids.next(line + "\n" + next)
				}
				entries = append(entries, crontabEntry{text: lines[i] + "\n" + lines[i+1], job: job})
				i++
				continue
			}
		}

		// Regular cron line or disabled line without a preceding name comment
		if job, ok := parseJobLine(line, "", scriptsDir); ok {
			job.Name = fmt.Sprintf("job-%d", autoIndex)
			autoIndex++
			job.ID = ids.next(line)
			entries = append(entries, crontabEntry{text: lines[i], job: job})
			continue
		}

		entries = append(entries, crontabEntry{text: lines[i]})
	}

	return entries
}

// applyNameComment sets the name, id and markers from a name comment line.
// CrontabLineFor writes "<name> @id:<id> @runner:<r> @once [tag:color]
// {project}", so the suffixes come off in reverse: a name that happens to
// contain " @once" or brackets is never mistaken for a marker.
// The id stays empty when the comment has no @id: marker.
func applyNameComment(job Job, comment string) Job {
	name := strings.TrimSpace(strings.TrimPrefix(comment, "#"))
	name, job.Project = extractProject(name)
	name, job.Tag, job.TagColor = extractTag(name)
	name, job.OneShot = extractOnce(name)
	name, job.ID = extractID(name)
	job.Name, job.Runner = extractRunner(name)
	return job
}

// extractOnce strips the @once marker from the end of a name comment whose
// [tag] and {project} suffixes are already removed. Returns the clean name
// and whether the marker was present.
func extractOnce(name string) (string, bool) {
	clean, ok := strings.CutSuffix(name, " @once")
	return strings.TrimSpace(clean), ok
}

// extractTag parses a tag suffix from a name like "Job Name [PP:#f38ba8]".
// Returns the clean name, tag text, and tag color. The color is split off at
// the last colon, so a tag may itself contain colons ("env:prod").
func extractTag(name string) (string, string, string) {
	openIdx := strings.LastIndex(name, "[")
	if openIdx == -1 || !strings.HasSuffix(name, "]") {
		return name, "", ""
	}
	inner := name[openIdx+1 : len(name)-1]
	sep := strings.LastIndex(inner, ":")
	if sep <= 0 || sep == len(inner)-1 {
		return name, "", ""
	}
	cleanName := strings.TrimSpace(name[:openIdx])
	return cleanName, inner[:sep], inner[sep+1:]
}

// extractID parses an ID marker from a name like "Job Name @id:a1b2c3d4".
// Returns the clean name and the ID string.
func extractID(name string) (string, string) {
	const marker = " @id:"
	idx := strings.Index(name, marker)
	if idx == -1 {
		return name, ""
	}
	idStart := idx + len(marker)
	rest := name[idStart:]
	// Extract contiguous ID characters
	idEnd := 0
	for idEnd < len(rest) && IsIDChar(rest[idEnd]) {
		idEnd++
	}
	if idEnd == 0 {
		return name, ""
	}
	id := rest[:idEnd]
	cleanName := strings.TrimSpace(name[:idx] + rest[idEnd:])
	return cleanName, id
}

// extractProject parses a project suffix from a name like "Job Name {my-project}".
// Returns the clean name and project string.
func extractProject(name string) (string, string) {
	openIdx := strings.LastIndex(name, "{")
	if openIdx == -1 || !strings.HasSuffix(name, "}") {
		return name, ""
	}
	project := name[openIdx+1 : len(name)-1]
	if project == "" {
		return name, ""
	}
	cleanName := strings.TrimSpace(name[:openIdx])
	return cleanName, project
}

func isNameComment(line string) bool {
	if !strings.HasPrefix(line, "#") {
		return false
	}
	if strings.HasPrefix(line, "#DISABLED ") {
		return false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(line, "#"))
	if rest == "" {
		return false
	}
	// A commented assignment like "# PATH=/bin" is not a name. A managed
	// name may contain "=" but the formatter also gives it an explicit ID.
	if strings.Contains(strings.Fields(rest)[0], "=") {
		_, id := extractID(rest)
		return id != ""
	}
	return true
}

func parseJobLine(line, name, scriptsDir string) (Job, bool) {
	// Disabled job
	if strings.HasPrefix(line, "#DISABLED ") {
		rest := strings.TrimPrefix(line, "#DISABLED ")
		schedule, rawCmd, ok := splitCronLine(rest)
		if !ok {
			return Job{}, false
		}
		return Job{
			Name:     name,
			Schedule: schedule,
			Command:  jobCommand(rawCmd, scriptsDir),
			Enabled:  false,
			Wrapped:  IsCurrentFormat(rawCmd),
			ExecLine: IsExecLine(rawCmd),
		}, true
	}

	// Skip other comments
	if strings.HasPrefix(line, "#") {
		return Job{}, false
	}

	// Active job
	schedule, rawCmd, ok := splitCronLine(line)
	if !ok {
		return Job{}, false
	}
	return Job{
		Name:     name,
		Schedule: schedule,
		Command:  jobCommand(rawCmd, scriptsDir),
		Enabled:  true,
		Wrapped:  IsCurrentFormat(rawCmd),
		ExecLine: IsExecLine(rawCmd),
	}, true
}

// splitCronLine splits a cron line into schedule (5 fields) and command.
// Env assignments and @special schedules (@reboot, @daily, ...) are not
// job lines lazycron manages; they are kept verbatim as foreign lines.
func splitCronLine(line string) (schedule, command string, ok bool) {
	fields := strings.Fields(line)
	if len(fields) < 6 || strings.HasPrefix(fields[0], "@") || isEnvAssignment(line) {
		return "", "", false
	}
	schedule = strings.Join(fields[:5], " ")

	// Walk past the first 5 whitespace-separated fields to preserve original spacing in command.
	pos := 0
	for i := 0; i < 5; i++ {
		for pos < len(line) && (line[pos] == ' ' || line[pos] == '\t') {
			pos++
		}
		for pos < len(line) && line[pos] != ' ' && line[pos] != '\t' {
			pos++
		}
	}
	command = strings.TrimSpace(line[pos:])
	return schedule, command, true
}

// envAssignment matches a crontab environment line: NAME=value or NAME = value.
var envAssignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*\s*=`)

func isEnvAssignment(line string) bool {
	return envAssignment.MatchString(line)
}
