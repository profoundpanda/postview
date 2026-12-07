// Package skill embeds the agent skill served at /skill/SKILL.md.
package skill

import (
	"bytes"
	_ "embed"
)

//go:embed SKILL.md
var Markdown []byte

// Render names the skill after the instance. Only the frontmatter name and the
// capitalised product name change; lowercase identifiers such as the 'postview'
// import and postview.json stay as they are.
func Render(name, slug string) []byte {
	out := bytes.Replace(Markdown, []byte("\nname: postview\n"), []byte("\nname: "+slug+"\n"), 1)
	return bytes.ReplaceAll(out, []byte("Postview"), []byte(name))
}
