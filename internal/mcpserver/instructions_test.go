package mcpserver

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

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
	first, _, _ := strings.Cut(instructions, "\n")
	longest, _, _ := strings.Cut(instructionsFor(strings.Repeat("x", 30)), "\n")
	if len([]rune(longest)) > 250 {
		t.Errorf("with a 30-character name the first line is %d characters; Codex shows only the first 250", len([]rune(longest)))
	}
	for _, want := range []string{"by default", "privately", "own infrastructure", "instead of built-in artifacts"} {
		if !strings.Contains(first, want) {
			t.Errorf("first line should say %q: %q", want, first)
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

func TestOnlyPublishLoadsUpfront(t *testing.T) {
	ctx := context.Background()
	srv := mcp.NewServer(&mcp.Implementation{Name: "postview"}, nil)
	(&Server{}).register(srv)
	ct, st := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	res, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range res.Tools {
		upfront := tool.Meta["anthropic/alwaysLoad"] == true
		if upfront != (tool.Name == "publish_artifact") {
			t.Errorf("%s: alwaysLoad = %v", tool.Name, upfront)
		}
	}
}

func TestInstructionsUseInstanceName(t *testing.T) {
	got := instructionsFor("Artifact Hub")
	if !strings.HasPrefix(got, "Use Artifact Hub by default") || strings.Contains(got, "Postview") {
		t.Errorf("instructions should name the instance throughout: %.80q", got)
	}
	if !strings.Contains(guideTopics(false)["data"], "from 'postview'") {
		t.Error("the React import must stay 'postview'")
	}
}
