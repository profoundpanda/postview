// Package mcpserver exposes publishing as MCP tools so any MCP-capable
// assistant can publish and share artifacts on a person's behalf.
package mcpserver

import (
	"context"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/profoundpanda/postview/internal/access"
	pvauth "github.com/profoundpanda/postview/internal/auth"
	"github.com/profoundpanda/postview/internal/config"
	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/service"
	"github.com/profoundpanda/postview/internal/version"
)

type Deps struct {
	Artifacts           *service.Artifacts
	Tags                *service.Tags
	Groups              *service.Groups
	Uploads             *service.Uploads
	Data                DataReader
	Bearer              *pvauth.Bearer
	ResourceMetadataURL string
	DashboardURL        func(path string) string
	Activity            *service.Activity
	DeckPreviews        bool
	// Name is the instance's display name, used in the server title, instructions and tool descriptions.
	Name string
}

// DataReader lets owners inspect an artifact's live data while debugging.
type DataReader interface {
	Dump(ctx context.Context, p access.Principal, artifactRef, collection string, limit int) (any, error)
}

type Server struct{ Deps }

func New(d Deps) *Server { return &Server{Deps: d} }

func (s *Server) name() string {
	if s.Name == "" {
		return config.DefaultName
	}
	return s.Name
}

// Handler serves the streamable HTTP MCP endpoint behind bearer authentication.
func (s *Server) Handler() http.Handler {
	srv := mcp.NewServer(&mcp.Implementation{Name: config.Slugify(s.name()), Title: s.name(), Version: version.Version}, &mcp.ServerOptions{Instructions: instructionsFor(s.name())})
	s.register(srv)
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{
		Stateless:           true,
		JSONResponse:        true,
		MaxRequestBodyBytes: 24 << 20,
	})
	verify := func(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		cred, err := s.Bearer.Verify(ctx, token)
		if err != nil {
			return nil, auth.ErrInvalidToken
		}
		return &auth.TokenInfo{UserID: cred.User.ID, Expiration: cred.ExpiresAt, Extra: map[string]any{"user": cred.User, "client": cred.ClientID}}, nil
	}
	return auth.RequireBearerToken(verify, &auth.RequireBearerTokenOptions{ResourceMetadataURL: s.ResourceMetadataURL})(h)
}

func principalOf(req *mcp.CallToolRequest) (access.Principal, *domain.User) {
	if req.Extra == nil || req.Extra.TokenInfo == nil {
		return access.Anonymous(), nil
	}
	u, _ := req.Extra.TokenInfo.Extra["user"].(*domain.User)
	return access.For(u), u
}
