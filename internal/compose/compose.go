// Package compose adds a small, grounded generation layer on top of the
// reference table. It never invents a command family: it recognizes a known
// family from a retrieved entry and composes within that family's grammar.
package compose

import (
	"regexp"
	"strings"

	"github.com/chapmanjacobd/how/internal/index"
)

// Command returns a composed command when the request adds a modifier that
// the retrieved entry can express safely. Otherwise it returns false and the
// caller should keep the original entry.
func Command(query string, entry index.Entry) (string, bool) {
	return dockerPS(query, entry.Command)
}

// Options adds documented boolean flags to a command. It runs after
// placeholder filling so options already present in a tldr template are
// recognized and not added twice.
func Options(query, command string) (string, bool) {
	return optionAugment(query, command)
}

var (
	dockerPSRE          = regexp.MustCompile(`^\s*docker\s+(?:container\s+)?(?:ps|ls)\b`)
	dockerFormatFlagRE  = regexp.MustCompile(`(?:^|\s)(?:--format|-f)\s+(?:'([^']*)'|"([^"]*)"|(\S+))`)
	dockerFormatFieldRE = regexp.MustCompile(`\{\{\s*\.([A-Za-z][A-Za-z0-9]*)\s*\}\}`)
)

var dockerWordFields = map[string]string{
	"id": "ID", "ids": "ID",
	"name": "Names", "names": "Names",
	"hostname": "Names", "hostnames": "Names",
	"image": "Image", "images": "Image",
	"repo": "Image", "repository": "Image", "repositories": "Image",
	"command": "Command", "commands": "Command", "cmd": "Command",
	"created": "CreatedAt", "creation": "CreatedAt",
	"uptime": "RunningFor", "age": "RunningFor",
	"port": "Ports", "ports": "Ports", "mapping": "Ports", "mappings": "Ports",
	"status": "Status", "statuses": "Status",
	"state": "State", "states": "State",
	"size": "Size", "sizes": "Size",
	"label": "Labels", "labels": "Labels",
	"network": "Networks", "networks": "Networks",
	"mount": "Mounts", "mounts": "Mounts",
	"volume": "Mounts", "volumes": "Mounts",
}

// dockerPS composes a docker ps --format command. The base entry supplies the
// command family and any flags; the request supplies the columns to show.
func dockerPS(query, command string) (string, bool) {
	if !dockerPSRE.MatchString(command) {
		return "", false
	}

	requested := dockerRequestedFields(query)
	if len(requested) == 0 {
		return "", false
	}

	format, hasFormat := dockerFormat(command)
	fields := dockerFormatFields(format)
	if !hasFormat && len(fields) == 0 {
		// A plain docker ps command has no columns to extend. Use the
		// container name as the identifier unless the request asks for IDs.
		if !contains(fields, "ID") && !contains(fields, "Names") &&
			!contains(requested, "ID") {
			fields = append(fields, "Names")
		}
	}

	added := false
	for _, field := range requested {
		if !contains(fields, field) {
			fields = append(fields, field)
			added = true
		}
	}
	if !added {
		return "", false
	}

	if strings.HasPrefix(strings.TrimSpace(format), "table ") {
		format = "table " + dockerFormatColumns(fields)
	} else {
		format = dockerFormatColumns(fields)
	}

	base := "docker ps"
	if hasDockerFlag(command, "-a") || hasDockerFlag(command, "--all") {
		base += " -a"
	}
	if hasDockerFlag(command, "--no-trunc") {
		base += " --no-trunc"
	}
	if hasDockerFlag(command, "--size") {
		base += " --size"
	}
	return base + " --format '" + format + "'", true
}

func dockerRequestedFields(query string) []string {
	words := splitWords(query)
	var fields []string
	for _, word := range words {
		field, ok := dockerWordFields[word]
		if !ok || contains(fields, field) {
			continue
		}
		fields = append(fields, field)
	}
	return fields
}

func dockerFormat(command string) (string, bool) {
	if i := strings.Index(command, "|"); i >= 0 {
		command = command[:i]
	}
	match := dockerFormatFlagRE.FindStringSubmatch(command)
	if len(match) == 0 {
		return "", false
	}
	for _, value := range match[1:] {
		if value != "" {
			return value, true
		}
	}
	return "", true
}

func dockerFormatFields(format string) []string {
	var fields []string
	for _, match := range dockerFormatFieldRE.FindAllStringSubmatch(format, -1) {
		field := match[1]
		if !contains(fields, field) {
			fields = append(fields, field)
		}
	}
	return fields
}

func dockerFormatColumns(fields []string) string {
	parts := make([]string, len(fields))
	for i, field := range fields {
		parts[i] = "{{." + field + "}}"
	}
	return strings.Join(parts, `\t`)
}

func hasDockerFlag(command, flag string) bool {
	prefix := command
	if i := strings.Index(prefix, "--format"); i >= 0 {
		prefix = prefix[:i]
	}
	if i := strings.Index(prefix, "|"); i >= 0 {
		prefix = prefix[:i]
	}
	for _, field := range strings.Fields(prefix) {
		if field == flag {
			return true
		}
	}
	return false
}

func splitWords(text string) []string {
	var words []string
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			words = append(words, strings.ToLower(b.String()))
			b.Reset()
		}
	}
	for _, r := range text {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return words
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
