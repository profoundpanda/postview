package skill

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestRenderNamesTheInstance(t *testing.T) {
	got := string(Render("Artifact Hub", "artifact-hub"))
	if !strings.Contains(got, "\nname: artifact-hub\n") {
		t.Error("frontmatter name should be the slug")
	}
	if strings.Contains(got, "Postview") || !strings.Contains(got, "# Publishing with Artifact Hub") {
		t.Error("product name should be replaced throughout")
	}
	if !strings.Contains(got, "from 'postview'") {
		t.Error("the React import must stay 'postview'")
	}
	if string(Render("Postview", "postview")) != string(Markdown) {
		t.Error("the default name should leave the skill unchanged")
	}
}

func TestNameFollowsClaudeRules(t *testing.T) {
	for slug, want := range map[string]string{
		"artifact-hub":          "artifact-hub",
		"claude-pages":          "postview",
		"anthropic-docs":        "postview",
		"":                      "postview",
		strings.Repeat("a", 65): "postview",
	} {
		if got := Name(slug); got != want {
			t.Errorf("Name(%q) = %q, want %q", slug, got, want)
		}
	}
}

func TestDescriptionFitsClaudeLimit(t *testing.T) {
	md := string(Render(strings.Repeat("Long Instance Name ", 3), "long-instance-name"))
	_, rest, _ := strings.Cut(md, "\ndescription: ")
	desc, _, _ := strings.Cut(rest, "\n")
	if n := len([]rune(desc)); n == 0 || n > 1024 || strings.ContainsAny(desc, "<>") {
		t.Errorf("description must be 1–1024 characters without XML tags, got %d", n)
	}
}

func TestZipHoldsTheSkillFolder(t *testing.T) {
	data, err := Zip("Artifact Hub", "artifact-hub")
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 1 || zr.File[0].Name != "artifact-hub/SKILL.md" {
		t.Fatalf("zip should hold only artifact-hub/SKILL.md, got %v", zr.File)
	}
	f, _ := zr.File[0].Open()
	got, _ := io.ReadAll(f)
	if !bytes.Equal(got, Render("Artifact Hub", "artifact-hub")) {
		t.Error("zipped SKILL.md differs from the rendered skill")
	}
}
