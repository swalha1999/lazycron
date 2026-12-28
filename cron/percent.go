package cron

import "strings"

// Cron handles % before the shell sees any quotes. Put each escaped %
// outside the quoted parts so a backslash in the name cannot escape ours.
func quoteCronName(name string) string {
	return strings.ReplaceAll(ShellQuote(name), "%", "'\\%'")
}

// decodeCronCommand moves a hand-written command from a crontab into a
// script, where cron will no longer process its percent escapes or stdin.
func decodeCronCommand(raw string) string {
	if !strings.Contains(raw, "%") {
		return raw
	}

	var cmd strings.Builder
	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case '\\':
			if i+1 < len(raw) {
				i++
				if raw[i] != '%' {
					cmd.WriteByte('\\')
				}
			}
		case '%':
			return withCronInput(cmd.String(), raw[i+1:])
		}
		cmd.WriteByte(raw[i])
	}
	return cmd.String()
}

// Cron sends the rest of the line to the entire command, including any
// pipelines or lists. Quote the data so the shell never interprets it.
func withCronInput(command, input string) string {
	if command == "" {
		return ":" // An empty shell command does nothing.
	}
	input = strings.NewReplacer("\\%", "%", "%", "\n").Replace(input)
	// Cron writes trailing backslashes separately, after deciding whether
	// the last non-backslash byte needs a terminating newline.
	last := strings.TrimRight(input, "\\")
	if last != "" && !strings.HasSuffix(last, "\n") {
		input += "\n"
	}
	return "printf '%s' " + ShellQuote(input) + " | (\n" + command + "\n)"
}
