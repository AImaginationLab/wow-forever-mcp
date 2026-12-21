// Package skills embeds the Agent Skills shipped in this directory, so the
// server can serve the exact same bytes over the MCP Skills extension.
package skills

import (
	"bufio"
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

//go:embed */SKILL.md
var files embed.FS

// Skill is one embedded skill.
type Skill struct {
	Name        string
	Description string
	Frontmatter map[string]string
	Content     []byte // the whole SKILL.md
	Body        string // the instructions after the frontmatter
}

// All returns the embedded skills, sorted by name.
func All() ([]Skill, error) {
	paths, err := fs.Glob(files, "*/SKILL.md")
	if err != nil {
		return nil, err
	}
	out := make([]Skill, 0, len(paths))
	for _, p := range paths {
		b, err := files.ReadFile(p)
		if err != nil {
			return nil, err
		}
		s, err := parse(b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		if s.Name != path.Dir(p) {
			return nil, fmt.Errorf("%s: name %q does not match its directory", p, s.Name)
		}
		out = append(out, s)
	}
	return out, nil
}

var keyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// frontmatterLine reads one "key: value" line of the YAML subset we accept:
// flat keys, and values that are either plain scalars that YAML reads the
// same way (no ": ", no " #", no leading indicator) or simply quoted strings
// without escapes. Anything else is rejected rather than misread.
func frontmatterLine(line string) (string, string, error) {
	if line == "" || line[0] == ' ' || line[0] == '\t' {
		return "", "", fmt.Errorf("frontmatter line %q: nested or indented YAML is not supported", line)
	}
	k, v, ok := strings.Cut(line, ": ") // YAML needs a space after the colon
	k, v = strings.TrimSpace(k), strings.TrimSpace(v)
	if !ok || !keyPattern.MatchString(k) {
		return "", "", fmt.Errorf("frontmatter line %q: want \"key: value\"", line)
	}
	if v == "" {
		return "", "", fmt.Errorf("frontmatter %q: empty or nested values are not supported", k)
	}
	if q := v[0]; q == '"' || q == '\'' {
		if len(v) < 2 || v[len(v)-1] != q || strings.ContainsRune(v[1:len(v)-1], rune(q)) || strings.Contains(v, "\\") {
			return "", "", fmt.Errorf("frontmatter %q: quote the value once, without escapes", k)
		}
		return k, v[1 : len(v)-1], nil
	}
	if !plainScalar(v) {
		return "", "", fmt.Errorf("frontmatter %q: quote this value; YAML would not read it as plain text", k)
	}
	return k, v, nil
}

// yamlNonString matches plain scalars YAML reads as something other than a
// string: booleans, null and numbers (YAML 1.1 and 1.2 forms).
var yamlNonString = regexp.MustCompile(`(?i)^(y|n|yes|no|on|off|true|false|null|~|[-+]?(\d[\d_]*(\.\d*)?|\.\d+)(e[-+]?\d+)?|0x[0-9a-f_]+|0o?[0-7_]+|0b[01_]+|[-+]?\.(inf|nan))$`)

// plainScalar reports whether YAML reads v, unquoted, as exactly the string v.
func plainScalar(v string) bool {
	switch {
	case strings.ContainsAny(v[:1], "[]{}&*!|>%@`,?-#'\""):
		return false // a leading indicator character
	case strings.Contains(v, ": ") || strings.HasSuffix(v, ":"):
		return false // a mapping
	case strings.Contains(v, " #") || strings.Contains(v, "\t#"):
		return false // a comment
	case yamlNonString.MatchString(v):
		return false
	}
	return true
}

// parse reads simple "key: value" YAML frontmatter between --- lines.
func parse(b []byte) (Skill, error) {
	s := Skill{Content: b, Frontmatter: map[string]string{}}
	sc := bufio.NewScanner(bytes.NewReader(b))
	if !sc.Scan() || sc.Text() != "---" {
		return s, fmt.Errorf("missing frontmatter")
	}
	var body strings.Builder
	inFront := true
	for sc.Scan() {
		line := sc.Text()
		switch {
		case inFront && line == "---":
			inFront = false
		case inFront:
			k, v, err := frontmatterLine(line)
			if err != nil {
				return s, err
			}
			s.Frontmatter[k] = v
		default:
			body.WriteString(line)
			body.WriteByte('\n')
		}
	}
	if inFront {
		return s, fmt.Errorf("unterminated frontmatter")
	}
	s.Name, s.Description = s.Frontmatter["name"], s.Frontmatter["description"]
	if s.Name == "" || s.Description == "" {
		return s, fmt.Errorf("frontmatter needs name and description")
	}
	s.Body = strings.TrimSpace(body.String())
	return s, sc.Err()
}
