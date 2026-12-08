package skill

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"regexp"
	"testing"
)

var hub = Instance{
	Name: "Artifact Hub", Slug: "artifact-hub", BaseURL: "https://hub.example.com",
	MCPURL: "https://hub.example.com/mcp", ZipURL: "https://hub.example.com/plugin/plugin.zip", Release: "v0.2.0",
}

func unzip(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range zr.File {
		r, _ := f.Open()
		out[f.Name], _ = io.ReadAll(r)
		r.Close()
	}
	return out
}

func TestPluginLayout(t *testing.T) {
	data, err := Plugin(hub)
	if err != nil {
		t.Fatal(err)
	}
	files := unzip(t, data)
	if len(files) != 3 {
		t.Fatalf("files = %v", files)
	}
	var manifest struct {
		Name, DisplayName, Version, Description string
	}
	if err := json.Unmarshal(files["artifact-hub/.claude-plugin/plugin.json"], &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Name != "artifact-hub" || manifest.DisplayName != "Artifact Hub" || manifest.Description == "" {
		t.Errorf("manifest = %+v", manifest)
	}
	if !regexp.MustCompile(`^0\.2\.0\+[0-9a-f]{8}$`).MatchString(manifest.Version) {
		t.Errorf("version = %q", manifest.Version)
	}
	var mcp struct {
		MCPServers map[string]struct{ Type, URL string } `json:"mcpServers"`
	}
	if err := json.Unmarshal(files["artifact-hub/.mcp.json"], &mcp); err != nil {
		t.Fatal(err)
	}
	if s := mcp.MCPServers["artifact-hub"]; s.Type != "http" || s.URL != hub.MCPURL {
		t.Errorf(".mcp.json = %s", files["artifact-hub/.mcp.json"])
	}
	if !bytes.Equal(files["artifact-hub/skills/artifact-hub/SKILL.md"], Render("Artifact Hub", "artifact-hub")) {
		t.Error("the plugin should carry the rendered skill")
	}
}

func TestPluginIsStableAndVersionFollowsContents(t *testing.T) {
	a, _ := Plugin(hub)
	b, _ := Plugin(hub)
	if !bytes.Equal(a, b) {
		t.Fatal("the same instance must produce the same bytes, or the marketplace checksum breaks")
	}
	moved := hub
	moved.MCPURL = "https://other.example.com/mcp"
	c, _ := Plugin(moved)
	if v1, v2 := mustVersion(t, a), mustVersion(t, c); v1 == v2 {
		t.Errorf("a new connector URL must change the version, both %q", v1)
	}
	dev := hub
	dev.Release = "dev"
	if v := mustVersion(t, mustPlugin(t, dev)); !regexp.MustCompile(`^0\.0\.0-dev\+[0-9a-f]{8}$`).MatchString(v) {
		t.Errorf("dev version = %q", v)
	}
}

func TestMarketplacePointsAtTheZip(t *testing.T) {
	data := mustPlugin(t, hub)
	raw, err := Marketplace(hub, data)
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Name    string
		Owner   struct{ Name string }
		Plugins []struct {
			Name, Version string
			Source        map[string]string
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if m.Name != "artifact-hub" || m.Owner.Name != "Artifact Hub" || len(m.Plugins) != 1 {
		t.Fatalf("marketplace = %s", raw)
	}
	p := m.Plugins[0]
	if p.Name != "artifact-hub" || p.Version != mustVersion(t, data) || p.Source["source"] != "archive" || p.Source["url"] != hub.ZipURL || p.Source["sha256"] != hex.EncodeToString(sum[:]) {
		t.Errorf("plugin entry = %+v", p)
	}
}

func mustPlugin(t *testing.T, in Instance) []byte {
	t.Helper()
	data, err := Plugin(in)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func mustVersion(t *testing.T, data []byte) string {
	t.Helper()
	v, err := zippedVersion(data)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
