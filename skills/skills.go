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
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				return s, fmt.Errorf("bad frontmatter line %q", line)
			}
			s.Frontmatter[strings.TrimSpace(k)] = strings.TrimSpace(v)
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
