package api

import (
	"os"
	"strings"
	"testing"
)

// TestEveryRouteIsDocumented keeps docs/api.md in step with the routes: a new
// route fails this test until it has a "### `METHOD /path`" entry.
func TestEveryRouteIsDocumented(t *testing.T) {
	doc, err := os.ReadFile("../../docs/api.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range (&API{}).allRoutes() {
		if !strings.Contains(string(doc), "### `"+r.pattern+"`") {
			t.Errorf("docs/api.md has no entry for %s", r.pattern)
		}
	}
}
