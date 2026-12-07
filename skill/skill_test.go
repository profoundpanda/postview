package skill

import (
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
