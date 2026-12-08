// Package skill embeds the agent skill served at /skill/SKILL.md and /skill/skill.zip.
package skill

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"regexp"
	"strings"
	"time"
)

//go:embed SKILL.md
var Markdown []byte

const defaultName = "postview"

var validName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Name is the skill's name for an instance slug. Claude accepts up to 64 lowercase letters, digits and
// hyphens, and refuses names containing "claude" or "anthropic", so other slugs fall back to "postview".
func Name(slug string) string {
	if len(slug) > 64 || !validName.MatchString(slug) || strings.Contains(slug, "claude") || strings.Contains(slug, "anthropic") {
		return defaultName
	}
	return slug
}

// Render names the skill after the instance. Only the frontmatter name and the
// capitalised product name change; lowercase identifiers such as the 'postview'
// import and postview.json stay as they are.
func Render(name, slug string) []byte {
	out := bytes.Replace(Markdown, []byte("\nname: postview\n"), []byte("\nname: "+Name(slug)+"\n"), 1)
	return bytes.ReplaceAll(out, []byte("Postview"), []byte(name))
}

// Zip packages the skill for upload to Claude: a folder named after the skill holding SKILL.md,
// which is the layout Claude's skill upload expects.
func Zip(name, slug string) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.CreateHeader(&zip.FileHeader{Name: Name(slug) + "/SKILL.md", Method: zip.Deflate, Modified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(Render(name, slug)); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
