package mcpserver

import (
	"strings"
	"testing"

	"github.com/profoundpanda/postview/internal/domain"
)

func TestInstructionsLeadWithWhenToPublish(t *testing.T) {
	const maxBytes = 2560
	if n := len(instructions); n > maxBytes {
		t.Errorf("instructions are %d bytes; keep them under %d and move detail into guide topics", n, maxBytes)
	}
	for _, want := range []string{"third-party host", "When to use it:", "instead of built-in artifacts", "New artifacts are private"} {
		if i := strings.Index(instructions, want); i < 0 || i > 900 {
			t.Errorf("%q should appear in the first 900 bytes of the instructions (found at %d)", want, i)
		}
	}
	for topic := range guideTopics(false) {
		if !strings.Contains(instructions, `"`+topic+`"`) {
			t.Errorf("instructions don't point to guide topic %q", topic)
		}
	}
}

func TestDeckGuideSaysWhetherDecksPreview(t *testing.T) {
	for _, previews := range []bool{true, false} {
		got := guideTopics(previews)["decks"]
		if strings.Contains(got, "%!") {
			t.Fatalf("previews=%v: deck guide is badly formatted", previews)
		}
		if shows := strings.Contains(got, "shows .pptx files as slides"); shows != previews {
			t.Errorf("previews=%v: deck guide says decks preview = %v", previews, shows)
		}
	}
}

func TestNewAgentPublishesArePrivate(t *testing.T) {
	cases := []struct {
		name string
		in   PublishOptions
		want domain.AccessLevel
	}{
		{"new without access", PublishOptions{Title: "Report"}, domain.AccessPrivate},
		{"new with access", PublishOptions{Title: "Report", Access: "internal_view"}, domain.AccessInternalView},
		{"update keeps its access", PublishOptions{Artifact: "q3-report"}, ""},
	}
	for _, c := range cases {
		if got := c.in.input().Access; got != c.want {
			t.Errorf("%s: access = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSharingNoteCoversEveryLevel(t *testing.T) {
	for _, level := range []domain.AccessLevel{domain.AccessPrivate, domain.AccessInternalView, domain.AccessInternalWrite, domain.AccessPublicPassword, domain.AccessPublic} {
		if sharing(level, "https://pv.example.com/a/x") == "" {
			t.Errorf("no sharing note for %s", level)
		}
	}
	if note := sharing(domain.AccessPrivate, "https://pv.example.com/a/x"); !strings.Contains(note, "set_access") {
		t.Errorf("private note should offer set_access: %q", note)
	}
}
