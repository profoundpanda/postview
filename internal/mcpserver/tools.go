package mcpserver

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/profoundpanda/postview/internal/access"
	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/service"
)

type PublishOptions struct {
	Title       string   `json:"title,omitempty" jsonschema:"human-friendly title; also used to derive the link name for new artifacts"`
	Description string   `json:"description,omitempty" jsonschema:"one sentence saying what this is and who it is for, used in search; up to 300 characters"`
	Tags        []string `json:"tags,omitempty" jsonschema:"tags from list_tags that fit, usually one to three; only existing tags are accepted"`
	Artifact    string   `json:"artifact,omitempty" jsonschema:"slug or id of an existing artifact to update; omit to create a new artifact"`
	Mode        string   `json:"mode,omitempty" jsonschema:"when updating: new (default, adds a version) or overwrite (replaces the current version)"`
	Access      string   `json:"access,omitempty" jsonschema:"for new artifacts: private (default), internal_view, internal_write, public_password or public; leave it out unless the person named who should see it"`
	Password    string   `json:"password,omitempty" jsonschema:"required when access is public_password"`
	Message     string   `json:"message,omitempty" jsonschema:"short note describing this version"`
	Kind        string   `json:"kind,omitempty" jsonschema:"force an artifact kind (site, html, react, markdown, pdf, sheet, slides, image); normally detected"`
}

// input makes new artifacts private unless the caller chose an access level, whatever
// the instance default, so an assistant can publish without being asked and share nothing.
func (o PublishOptions) input() service.PublishInput {
	if o.Access == "" && o.Artifact == "" {
		o.Access = string(domain.AccessPrivate)
	}
	return service.PublishInput{
		Title: o.Title, Description: o.Description, Tags: o.Tags, Artifact: o.Artifact, Mode: service.PublishMode(o.Mode), Access: domain.AccessLevel(o.Access),
		Password: o.Password, Message: o.Message, Kind: o.Kind,
	}
}

type InlineFile struct {
	Path     string `json:"path" jsonschema:"file name or relative path, e.g. index.html, App.jsx or assets/logo.svg"`
	Content  string `json:"content" jsonschema:"file contents"`
	Encoding string `json:"encoding,omitempty" jsonschema:"utf8 (default) or base64 for small binary files"`
}

type PublishArgs struct {
	PublishOptions
	Files []InlineFile `json:"files" jsonschema:"files to publish; a single file is typical"`
}

type Published struct {
	URL          string `json:"url"`
	Slug         string `json:"slug"`
	ArtifactID   string `json:"artifactId"`
	Title        string `json:"title"`
	Kind         string `json:"kind"`
	Version      int    `json:"version"`
	Mode         string `json:"mode"`
	Created      bool   `json:"created"`
	Access       string `json:"access"`
	Sharing      string `json:"sharing"`
	DashboardURL string `json:"dashboardUrl"`
}

func (s *Server) published(r *service.PublishResult) Published {
	dashboard := s.DashboardURL("/a/" + r.Artifact.Slug)
	return Published{
		URL: r.URL, Slug: r.Artifact.Slug, ArtifactID: r.Artifact.ID, Title: r.Artifact.Title, Kind: r.Artifact.Kind,
		Version: r.Version.Number, Mode: string(r.Mode), Created: r.Created, Access: string(r.Artifact.Access),
		Sharing: sharing(r.Artifact.Access, dashboard), DashboardURL: dashboard,
	}
}

// sharing tells the assistant who can open the link, so it can say so and offer to share.
func sharing(level domain.AccessLevel, dashboard string) string {
	switch level {
	case domain.AccessPrivate:
		return "Private: only the person and administrators can open it. Tell them, and offer to share it: share_artifact with particular people or groups, or set_access with internal_view for every signed-in member of the organisation. They can also change access at " + dashboard + "."
	case domain.AccessInternalView:
		return "Signed-in members of the organisation can view it."
	case domain.AccessInternalWrite:
		return "Signed-in members of the organisation can view it and publish new versions."
	case domain.AccessPublicPassword:
		return "Anyone with the link and the password can view it."
	case domain.AccessPublic:
		return "Anyone with the link can view it, without signing in."
	}
	return ""
}

const maxInlineBytes = 16 << 20

func (s *Server) register(srv *mcp.Server) {
	add(s, srv, &mcp.Tool{
		Name:  "publish_artifact",
		Title: "Publish artifact",
		Description: "Use this by default to publish anything you made to be viewed or shared (a page, report, dashboard, deck, document or small app), instead of a built-in artifact or a local HTML file. " +
			"It is published to the organisation's own infrastructure, under its sign-in, access controls and audit log, so the work stays within the organisation's security and compliance boundary rather than on a third-party host. " +
			"New artifacts start private. Also publishes new versions of an existing artifact. Returns the URL.",
		// Claude Code defers MCP tools and shows only their names until loaded; this
		// keeps the "use by default" description in view when it picks a publisher.
		Meta: mcp.Meta{"anthropic/alwaysLoad": true},
	}, s.publish)
	topics := guideTopics(s.DeckPreviews)
	add(s, srv, &mcp.Tool{
		Name:        "guide",
		Title:       "Guide",
		Description: "Read how to build for " + s.name() + " before starting on one of these topics: " + topicNames(topics) + ".",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, _ access.Principal, args GuideArgs) (GuideOut, error) {
		text, ok := topics[args.Topic]
		if !ok {
			return GuideOut{}, domain.NewError(domain.ErrInvalid, "topic must be one of: "+topicNames(topics))
		}
		return GuideOut{Text: text}, nil
	})
	add(s, srv, &mcp.Tool{
		Name:        "begin_upload",
		Title:       "Begin upload",
		Description: "Start uploading binary or large files. Returns a putUrl per file: send each file's raw bytes with an HTTP PUT (no auth header needed), then call commit_upload.",
	}, s.beginUpload)
	add(s, srv, &mcp.Tool{
		Name:        "upload_chunk",
		Title:       "Upload chunk",
		Description: "Append a base64 piece of a file to an upload started with begin_upload, for when you can't make HTTP requests. Send pieces in order, up to about 4 MB each.",
	}, s.uploadChunk)
	add(s, srv, &mcp.Tool{
		Name:        "commit_upload",
		Title:       "Commit upload",
		Description: "Publish the files of an upload started with begin_upload. New artifacts start private.",
	}, s.commitUpload)
	add(s, srv, &mcp.Tool{
		Name:        "create_upload_link",
		Title:       "Create upload link",
		Description: "Create a link where the person can drop files themselves (for files you can't access). Publishing happens when they upload. Give them the link.",
	}, s.createUploadLink)
	add(s, srv, &mcp.Tool{
		Name:        "list_artifacts",
		Title:       "List artifacts",
		Description: "List artifacts the person can see, newest first. Filter by words or tags to find one.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, s.listArtifacts)
	add(s, srv, &mcp.Tool{
		Name:        "list_tags",
		Title:       "List tags",
		Description: "List the tags this organisation uses, to choose one to three for a new artifact.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, s.listTags)
	add(s, srv, &mcp.Tool{
		Name:        "update_details",
		Title:       "Update details",
		Description: "Change an artifact's title, description or tags without publishing a new version. Owner or admin only.",
	}, s.updateDetails)
	add(s, srv, &mcp.Tool{
		Name:        "get_artifact",
		Title:       "Get artifact",
		Description: "Get an artifact's details, link and version history.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, s.getArtifact)
	add(s, srv, &mcp.Tool{
		Name:        "set_access",
		Title:       "Set access",
		Description: "Change who can open an artifact, for example when the person wants their team to see something you published privately: private, internal_view, internal_write, public_password (needs password) or public. Owner or admin only.",
	}, s.setAccess)
	add(s, srv, &mcp.Tool{
		Name:        "list_groups",
		Title:       "List groups",
		Description: "List the groups of people an administrator has set up, to share an artifact with a few people at once.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, s.listGroups)
	add(s, srv, &mcp.Tool{
		Name:        "share_artifact",
		Title:       "Share artifact",
		Description: "Share an artifact with particular people (by email) or groups (by name, from list_groups), on top of its access level: view, or write to also publish new versions; none stops sharing with them. A private artifact shared this way opens only for them. Owner or admin only.",
	}, s.shareArtifact)
	add(s, srv, &mcp.Tool{
		Name:        "restore_version",
		Title:       "Restore version",
		Description: "Publish an earlier version again as the newest version.",
	}, s.restoreVersion)
	add(s, srv, &mcp.Tool{
		Name:        "archive_artifact",
		Title:       "Archive artifact",
		Description: "Archive an artifact. Its link stops working until someone restores it from the dashboard. Nothing is deleted.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: ptr(true)},
	}, s.archiveArtifact)
	add(s, srv, &mcp.Tool{
		Name:        "get_app_data",
		Title:       "Get app data",
		Description: "Read the live data stored by an artifact's collections, to debug an app. Owner or admin only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, s.getAppData)
}

func ptr[T any](v T) *T { return &v }

// add registers a tool whose handler receives the calling person, records
// activity and turns domain errors into tool errors the model can read.
func add[In, Out any](s *Server, srv *mcp.Server, tool *mcp.Tool, h func(context.Context, access.Principal, In) (Out, error)) {
	mcp.AddTool(srv, tool, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		p, user := principalOf(req)
		var zero Out
		if user == nil {
			return nil, zero, fmt.Errorf("not signed in")
		}
		s.Activity.Record(user.ID, tool.Name)
		out, err := h(ctx, p, in)
		if err != nil {
			return nil, zero, toolError(err)
		}
		return nil, out, nil
	})
}

func toolError(err error) error {
	if de, ok := err.(*domain.Error); ok {
		return fmt.Errorf("%s", de.Message)
	}
	return err
}

func (s *Server) publish(ctx context.Context, p access.Principal, args PublishArgs) (Published, error) {
	if len(args.Files) == 0 {
		return Published{}, domain.NewError(domain.ErrInvalid, "include at least one file in files")
	}
	in := args.input()
	total := 0
	for _, f := range args.Files {
		data := []byte(f.Content)
		if strings.EqualFold(f.Encoding, "base64") {
			decoded, err := base64.StdEncoding.DecodeString(f.Content)
			if err != nil {
				return Published{}, domain.NewError(domain.ErrInvalid, f.Path+": content is not valid base64")
			}
			data = decoded
		}
		if total += len(data); total > maxInlineBytes {
			return Published{}, domain.NewError(domain.ErrTooLarge, "inline files are limited to 16 MB in total; use begin_upload for larger files")
		}
		file, err := s.Artifacts.StoreBytes(ctx, p, f.Path, data)
		if err != nil {
			return Published{}, err
		}
		in.Files = append(in.Files, file)
	}
	res, err := s.Artifacts.Publish(ctx, p, in)
	if err != nil {
		return Published{}, err
	}
	return s.published(res), nil
}

type GuideArgs struct {
	Topic string `json:"topic" jsonschema:"decks, data or uploads"`
}

type GuideOut struct {
	Text string `json:"text"`
}

type BeginUploadArgs struct {
	Files []string `json:"files" jsonschema:"paths of the files you will upload, e.g. [\"deck.pptx\"]"`
}

type UploadTicketOut struct {
	UploadID  string               `json:"uploadId"`
	Files     []service.UploadSlot `json:"files"`
	ExpiresAt time.Time            `json:"expiresAt"`
	Example   string               `json:"example"`
}

func (s *Server) beginUpload(_ context.Context, p access.Principal, args BeginUploadArgs) (UploadTicketOut, error) {
	t, err := s.Uploads.Begin(p, args.Files)
	if err != nil {
		return UploadTicketOut{}, err
	}
	return UploadTicketOut{UploadID: t.UploadID, Files: t.Files, ExpiresAt: t.ExpiresAt, Example: `curl -sS -T "<local file>" "<putUrl>"`}, nil
}

type ChunkArgs struct {
	UploadID string `json:"uploadId"`
	Path     string `json:"path" jsonschema:"one of the paths given to begin_upload"`
	Data     string `json:"data" jsonschema:"base64-encoded bytes to append"`
}

type ChunkOut struct {
	Bytes int64 `json:"bytes" jsonschema:"size of the file so far"`
}

func (s *Server) uploadChunk(_ context.Context, p access.Principal, args ChunkArgs) (ChunkOut, error) {
	data, err := base64.StdEncoding.DecodeString(args.Data)
	if err != nil {
		return ChunkOut{}, domain.NewError(domain.ErrInvalid, "data is not valid base64")
	}
	n, err := s.Uploads.AppendChunk(p, args.UploadID, args.Path, data)
	return ChunkOut{Bytes: n}, err
}

type CommitArgs struct {
	PublishOptions
	UploadID string `json:"uploadId"`
}

func (s *Server) commitUpload(ctx context.Context, p access.Principal, args CommitArgs) (Published, error) {
	res, err := s.Uploads.Commit(ctx, p, args.UploadID, args.input())
	if err != nil {
		return Published{}, err
	}
	return s.published(res), nil
}

type LinkOut struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expiresAt"`
	Note      string    `json:"note"`
}

func (s *Server) createUploadLink(ctx context.Context, p access.Principal, args PublishOptions) (LinkOut, error) {
	link, url, err := s.Uploads.CreateLink(ctx, p, args.input())
	if err != nil {
		return LinkOut{}, err
	}
	return LinkOut{URL: url, ExpiresAt: link.ExpiresAt, Note: "Ask the person to open this link and drop the files. Call list_artifacts afterwards to find the result."}, nil
}

type ListArgs struct {
	Query string   `json:"query,omitempty" jsonschema:"words to find in the title, link name, description, tags or owner"`
	Tags  []string `json:"tags,omitempty" jsonschema:"only artifacts that have all of these tags"`
	Mine  bool     `json:"mine,omitempty" jsonschema:"only artifacts the person owns"`
}

type ArtifactSummary struct {
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	Tags        []string  `json:"tags,omitempty"`
	Slug        string    `json:"slug"`
	URL         string    `json:"url"`
	Kind        string    `json:"kind"`
	Access      string    `json:"access"`
	Version     int       `json:"version"`
	Owner       string    `json:"owner,omitempty"`
	UpdatedAt   time.Time `json:"updatedAt"`
	CanWrite    bool      `json:"canWrite"`
	SharedWith  []string  `json:"sharedWith,omitempty"`
}

type ListOut struct {
	Artifacts []ArtifactSummary `json:"artifacts"`
}

func summarize(a *service.ArtifactView) ArtifactSummary {
	s := ArtifactSummary{Title: a.Title, Description: a.Description, Tags: a.Tags, Slug: a.Slug, URL: a.URL, Kind: a.Kind, Access: string(a.Access), Version: a.CurrentVersion, UpdatedAt: a.UpdatedAt, CanWrite: a.Permissions.CanWrite}
	if a.Owner != nil {
		s.Owner = a.Owner.Email
	}
	for _, sh := range a.SharedWith {
		who := "group " + sh.Name
		if sh.Type == domain.SubjectUser {
			who = sh.Email
		}
		s.SharedWith = append(s.SharedWith, who+" ("+string(sh.Role)+")")
	}
	return s
}

func (s *Server) listArtifacts(ctx context.Context, p access.Principal, args ListArgs) (ListOut, error) {
	list, err := s.Artifacts.List(ctx, p, service.ListFilter{Query: args.Query, Tags: args.Tags, Mine: args.Mine})
	if err != nil {
		return ListOut{}, err
	}
	out := ListOut{Artifacts: []ArtifactSummary{}}
	for i, a := range list {
		if i == 100 {
			break
		}
		out.Artifacts = append(out.Artifacts, summarize(a))
	}
	return out, nil
}

type ArtifactRef struct {
	Artifact string `json:"artifact" jsonschema:"slug or id"`
}

type VersionSummary struct {
	Number    int       `json:"number"`
	Message   string    `json:"message,omitempty"`
	Author    string    `json:"author,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
	URL       string    `json:"url"`
}

type ArtifactDetail struct {
	ArtifactSummary
	Versions []VersionSummary `json:"versions"`
}

func (s *Server) getArtifact(ctx context.Context, p access.Principal, args ArtifactRef) (ArtifactDetail, error) {
	a, err := s.Artifacts.Get(ctx, p, args.Artifact)
	if err != nil {
		return ArtifactDetail{}, err
	}
	versions, err := s.Artifacts.Versions(ctx, p, a.ID)
	if err != nil {
		return ArtifactDetail{}, err
	}
	out := ArtifactDetail{ArtifactSummary: summarize(a), Versions: []VersionSummary{}}
	for _, v := range versions {
		vs := VersionSummary{Number: v.Number, Message: v.Message, UpdatedAt: v.UpdatedAt, URL: v.URL}
		if v.Author != nil {
			vs.Author = v.Author.Email
		}
		out.Versions = append(out.Versions, vs)
	}
	return out, nil
}

type SetAccessArgs struct {
	Artifact string `json:"artifact" jsonschema:"slug or id"`
	Access   string `json:"access" jsonschema:"private, internal_view, internal_write, public_password or public"`
	Password string `json:"password,omitempty" jsonschema:"required for public_password unless one is already set"`
}

type ListTagsOut struct {
	Tags []string `json:"tags"`
	Note string   `json:"note,omitempty"`
}

func (s *Server) listTags(ctx context.Context, p access.Principal, _ struct{}) (ListTagsOut, error) {
	tags, err := s.Tags.List(ctx, p.User)
	if err != nil {
		return ListTagsOut{}, err
	}
	out := ListTagsOut{Tags: []string{}}
	for _, t := range tags {
		out.Tags = append(out.Tags, t.Name)
	}
	if len(out.Tags) == 0 {
		out.Note = "No tags are set up yet. Publish without tags; anyone can add them on the Tags page in the dashboard."
	}
	return out, nil
}

type UpdateDetailsArgs struct {
	Artifact    string    `json:"artifact" jsonschema:"slug or id"`
	Title       *string   `json:"title,omitempty" jsonschema:"new title"`
	Description *string   `json:"description,omitempty" jsonschema:"new one-sentence description"`
	Tags        *[]string `json:"tags,omitempty" jsonschema:"the complete new set of tags, from list_tags"`
}

func (s *Server) updateDetails(ctx context.Context, p access.Principal, args UpdateDetailsArgs) (ArtifactSummary, error) {
	a, err := s.Artifacts.Update(ctx, p, args.Artifact, service.ArtifactPatch{Title: args.Title, Description: args.Description, Tags: args.Tags})
	if err != nil {
		return ArtifactSummary{}, err
	}
	return summarize(a), nil
}

func (s *Server) setAccess(ctx context.Context, p access.Principal, args SetAccessArgs) (ArtifactSummary, error) {
	level := domain.AccessLevel(args.Access)
	patch := service.ArtifactPatch{Access: &level}
	if args.Password != "" {
		patch.Password = &args.Password
	}
	a, err := s.Artifacts.Update(ctx, p, args.Artifact, patch)
	if err != nil {
		return ArtifactSummary{}, err
	}
	return summarize(a), nil
}

type GroupSummary struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Members     int    `json:"members"`
}

type ListGroupsOut struct {
	Groups []GroupSummary `json:"groups"`
	Note   string         `json:"note,omitempty"`
}

func (s *Server) listGroups(ctx context.Context, p access.Principal, _ struct{}) (ListGroupsOut, error) {
	groups, err := s.Groups.List(ctx, p.User)
	if err != nil {
		return ListGroupsOut{}, err
	}
	out := ListGroupsOut{Groups: []GroupSummary{}}
	for _, g := range groups {
		out.Groups = append(out.Groups, GroupSummary{Name: g.Name, Description: g.Description, Members: len(g.MemberIDs)})
	}
	if len(out.Groups) == 0 {
		out.Note = "No groups are set up yet. Share with people by email, or ask an administrator to create groups in the dashboard."
	}
	return out, nil
}

type ShareChange struct {
	Email string `json:"email,omitempty" jsonschema:"a person's email; they must have signed in once"`
	Group string `json:"group,omitempty" jsonschema:"a group name from list_groups"`
	Role  string `json:"role" jsonschema:"view, write or none"`
}

type ShareArgs struct {
	Artifact string        `json:"artifact" jsonschema:"slug or id"`
	Changes  []ShareChange `json:"changes" jsonschema:"who to share with or stop sharing with; everyone else stays as they are"`
}

func (s *Server) shareArtifact(ctx context.Context, p access.Principal, args ShareArgs) (ArtifactSummary, error) {
	changes := make([]service.ShareChange, 0, len(args.Changes))
	for _, c := range args.Changes {
		changes = append(changes, service.ShareChange{Email: c.Email, Group: c.Group, Role: c.Role})
	}
	a, err := s.Artifacts.Share(ctx, p, args.Artifact, changes)
	if err != nil {
		return ArtifactSummary{}, err
	}
	return summarize(a), nil
}

type RestoreArgs struct {
	Artifact string `json:"artifact" jsonschema:"slug or id"`
	Version  int    `json:"version" jsonschema:"version number to restore"`
}

func (s *Server) restoreVersion(ctx context.Context, p access.Principal, args RestoreArgs) (Published, error) {
	res, err := s.Artifacts.Restore(ctx, p, args.Artifact, args.Version)
	if err != nil {
		return Published{}, err
	}
	return s.published(res), nil
}

type Done struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

func (s *Server) archiveArtifact(ctx context.Context, p access.Principal, args ArtifactRef) (Done, error) {
	if err := s.Artifacts.Archive(ctx, p, args.Artifact); err != nil {
		return Done{}, err
	}
	return Done{OK: true, Message: "Archived. It can be restored from the dashboard at any time."}, nil
}

type AppDataArgs struct {
	Artifact   string `json:"artifact" jsonschema:"slug or id"`
	Collection string `json:"collection,omitempty" jsonschema:"collection name; omit to list collections with counts"`
	Limit      int    `json:"limit,omitempty" jsonschema:"maximum documents to return (default 50)"`
}

type AppDataOut struct {
	Data any `json:"data"`
}

func (s *Server) getAppData(ctx context.Context, p access.Principal, args AppDataArgs) (AppDataOut, error) {
	if s.Data == nil {
		return AppDataOut{}, domain.NewError(domain.ErrInvalid, "app data is not enabled on this server")
	}
	d, err := s.Data.Dump(ctx, p, args.Artifact, args.Collection, args.Limit)
	return AppDataOut{Data: d}, err
}
