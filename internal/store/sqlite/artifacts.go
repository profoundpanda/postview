package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/sqlitex"
	"github.com/profoundpanda/postview/internal/store"
)

// Tag names can't contain commas, so group_concat round-trips them.
const artifactSelect = `select a.id, a.slug, a.title, a.description, a.kind, a.owner_id, a.access, a.password_hash, a.password_sealed,
	coalesce(a.current_version_id, ''), coalesce(v.number, 0), a.created_at, a.updated_at, a.deleted_at,
	coalesce((select group_concat(tag, ',') from (select tag from artifact_tags where artifact_id = a.id order by tag)), ''),
	coalesce((select group_concat(subject_type || ':' || subject_id || ':' || role, ',') from artifact_grants where artifact_id = a.id), '')
	from artifacts a left join versions v on v.id = a.current_version_id`

func scanArtifact(r scanner) (*domain.Artifact, error) {
	var a domain.Artifact
	var created, updated, tags, grants string
	var deleted sql.NullString
	err := r.Scan(&a.ID, &a.Slug, &a.Title, &a.Description, &a.Kind, &a.OwnerID, &a.Access, &a.PasswordHash, &a.PasswordSealed,
		&a.CurrentVersionID, &a.CurrentVersion, &created, &updated, &deleted, &tags, &grants)
	if err != nil {
		return nil, notFound(err)
	}
	a.Tags = []string{}
	if tags != "" {
		a.Tags = strings.Split(tags, ",")
	}
	for _, g := range splitList(grants) {
		if typ, rest, ok := strings.Cut(g, ":"); ok {
			if id, role, ok := strings.Cut(rest, ":"); ok {
				a.Grants = append(a.Grants, domain.Grant{Type: domain.GrantSubject(typ), ID: id, Role: domain.GrantRole(role)})
			}
		}
	}
	a.CreatedAt, a.UpdatedAt, a.DeletedAt = sqlitex.ParseTime(created), sqlitex.ParseTime(updated), sqlitex.ParseTimePtr(deleted)
	return &a, nil
}

func (s *Store) CreateArtifact(ctx context.Context, a *domain.Artifact) error {
	_, err := s.q.ExecContext(ctx, `insert into artifacts (id, slug, title, description, kind, owner_id, access, password_hash, password_sealed, current_version_id, created_at, updated_at)
		values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.Slug, a.Title, a.Description, a.Kind, a.OwnerID, a.Access, a.PasswordHash, a.PasswordSealed, nullable(a.CurrentVersionID),
		sqlitex.FormatTime(a.CreatedAt), sqlitex.FormatTime(a.UpdatedAt))
	return err
}

func (s *Store) GetArtifact(ctx context.Context, id string) (*domain.Artifact, error) {
	return scanArtifact(s.q.QueryRowContext(ctx, artifactSelect+` where a.id = ?`, id))
}

func (s *Store) GetArtifactBySlug(ctx context.Context, slug string) (*domain.Artifact, error) {
	return scanArtifact(s.q.QueryRowContext(ctx, artifactSelect+` where a.slug = ?`, slug))
}

func (s *Store) ListArtifacts(ctx context.Context, f store.ArtifactFilter) ([]domain.Artifact, error) {
	var where []string
	var args []any
	switch {
	case f.OnlyDeleted:
		where = append(where, "a.deleted_at is not null")
	case !f.IncludeDeleted:
		where = append(where, "a.deleted_at is null")
	}
	if f.DeletedBefore != nil {
		where = append(where, "a.deleted_at < ?")
		args = append(args, sqlitex.FormatTime(*f.DeletedBefore))
	}
	if f.OwnerID != "" {
		where = append(where, "a.owner_id = ?")
		args = append(args, f.OwnerID)
	}
	for _, word := range strings.Fields(f.Search) {
		where = append(where, `(a.title like ? escape '\' or a.slug like ? escape '\' or a.description like ? escape '\'
			or exists (select 1 from artifact_tags t where t.artifact_id = a.id and t.tag like ? escape '\')
			or exists (select 1 from users u where u.id = a.owner_id and (u.name like ? escape '\' or u.email like ? escape '\')))`)
		like := "%" + likeEscaper.Replace(word) + "%"
		args = append(args, like, like, like, like, like, like)
	}
	for _, tag := range f.Tags {
		where = append(where, "exists (select 1 from artifact_tags t where t.artifact_id = a.id and t.tag = ?)")
		args = append(args, tag)
	}
	q := artifactSelect
	if len(where) > 0 {
		q += " where " + strings.Join(where, " and ")
	}
	rows, err := s.q.QueryContext(ctx, q+" order by a.updated_at desc", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Artifact
	for rows.Next() {
		a, err := scanArtifact(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

func (s *Store) UpdateArtifact(ctx context.Context, a *domain.Artifact) error {
	_, err := s.q.ExecContext(ctx, `update artifacts set slug = ?, title = ?, description = ?, kind = ?, owner_id = ?, access = ?, password_hash = ?, password_sealed = ?,
		current_version_id = ?, updated_at = ?, deleted_at = ? where id = ?`,
		a.Slug, a.Title, a.Description, a.Kind, a.OwnerID, a.Access, a.PasswordHash, a.PasswordSealed, nullable(a.CurrentVersionID),
		sqlitex.FormatTime(a.UpdatedAt), sqlitex.FormatTimePtr(a.DeletedAt), a.ID)
	return err
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func (s *Store) SetArtifactTags(ctx context.Context, artifactID string, tags []string) error {
	if _, err := s.q.ExecContext(ctx, `delete from artifact_tags where artifact_id = ?`, artifactID); err != nil {
		return err
	}
	for _, t := range tags {
		if _, err := s.q.ExecContext(ctx, `insert into artifact_tags (artifact_id, tag) values (?, ?) on conflict do nothing`, artifactID, t); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) DeleteArtifact(ctx context.Context, id string) error {
	_, err := s.q.ExecContext(ctx, `delete from artifacts where id = ?`, id)
	return err
}

func (s *Store) SlugTaken(ctx context.Context, slug string) (bool, error) {
	var n int
	err := s.q.QueryRowContext(ctx, `select count(*) from artifacts where slug = ?`, slug).Scan(&n)
	return n > 0, err
}

const versionColumns = `id, artifact_id, number, kind, manifest, data_config, message, coalesce(created_by, ''), created_at, updated_at`

func scanVersion(r scanner) (*domain.Version, error) {
	var v domain.Version
	var manifest string
	var dataConfig sql.NullString
	var created, updated string
	if err := r.Scan(&v.ID, &v.ArtifactID, &v.Number, &v.Kind, &manifest, &dataConfig, &v.Message, &v.CreatedBy, &created, &updated); err != nil {
		return nil, notFound(err)
	}
	if err := json.Unmarshal([]byte(manifest), &v.Manifest); err != nil {
		return nil, err
	}
	if dataConfig.Valid {
		v.DataConfig = json.RawMessage(dataConfig.String)
	}
	v.CreatedAt, v.UpdatedAt = sqlitex.ParseTime(created), sqlitex.ParseTime(updated)
	return &v, nil
}

func rawOrNil(m json.RawMessage) any {
	if len(m) == 0 {
		return nil
	}
	return string(m)
}

func (s *Store) CreateVersion(ctx context.Context, v *domain.Version) error {
	manifest, err := json.Marshal(v.Manifest)
	if err != nil {
		return err
	}
	_, err = s.q.ExecContext(ctx, `insert into versions (id, artifact_id, number, kind, manifest, data_config, message, created_by, created_at, updated_at) values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		v.ID, v.ArtifactID, v.Number, v.Kind, string(manifest), rawOrNil(v.DataConfig), v.Message, nullable(v.CreatedBy),
		sqlitex.FormatTime(v.CreatedAt), sqlitex.FormatTime(v.UpdatedAt))
	return err
}

func (s *Store) GetVersion(ctx context.Context, id string) (*domain.Version, error) {
	return scanVersion(s.q.QueryRowContext(ctx, `select `+versionColumns+` from versions where id = ?`, id))
}

func (s *Store) GetVersionByNumber(ctx context.Context, artifactID string, number int) (*domain.Version, error) {
	return scanVersion(s.q.QueryRowContext(ctx, `select `+versionColumns+` from versions where artifact_id = ? and number = ?`, artifactID, number))
}

func (s *Store) ListVersions(ctx context.Context, artifactID string) ([]domain.Version, error) {
	rows, err := s.q.QueryContext(ctx, `select `+versionColumns+` from versions where artifact_id = ? order by number desc`, artifactID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Version
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}

func (s *Store) UpdateVersionContent(ctx context.Context, v *domain.Version) error {
	manifest, err := json.Marshal(v.Manifest)
	if err != nil {
		return err
	}
	_, err = s.q.ExecContext(ctx, `update versions set kind = ?, manifest = ?, data_config = ?, message = ?, updated_at = ? where id = ?`,
		v.Kind, string(manifest), rawOrNil(v.DataConfig), v.Message, sqlitex.FormatTime(v.UpdatedAt), v.ID)
	return err
}

func (s *Store) MaxVersionNumber(ctx context.Context, artifactID string) (int, error) {
	var n int
	err := s.q.QueryRowContext(ctx, `select coalesce(max(number), 0) from versions where artifact_id = ?`, artifactID).Scan(&n)
	return n, err
}

func scanRevision(r scanner) (*domain.Revision, error) {
	var rev domain.Revision
	var manifest, replaced string
	var dataConfig, by sql.NullString
	if err := r.Scan(&rev.ID, &rev.VersionID, &rev.Kind, &manifest, &dataConfig, &by, &replaced); err != nil {
		return nil, notFound(err)
	}
	if err := json.Unmarshal([]byte(manifest), &rev.Manifest); err != nil {
		return nil, err
	}
	if dataConfig.Valid {
		rev.DataConfig = json.RawMessage(dataConfig.String)
	}
	rev.ReplacedBy, rev.ReplacedAt = by.String, sqlitex.ParseTime(replaced)
	return &rev, nil
}

const revisionColumns = `id, version_id, kind, manifest, data_config, replaced_by, replaced_at`

func (s *Store) CreateRevision(ctx context.Context, r *domain.Revision) error {
	manifest, err := json.Marshal(r.Manifest)
	if err != nil {
		return err
	}
	_, err = s.q.ExecContext(ctx, `insert into revisions (`+revisionColumns+`) values (?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.VersionID, r.Kind, string(manifest), rawOrNil(r.DataConfig), nullable(r.ReplacedBy), sqlitex.FormatTime(r.ReplacedAt))
	return err
}

func (s *Store) GetRevision(ctx context.Context, id string) (*domain.Revision, error) {
	return scanRevision(s.q.QueryRowContext(ctx, `select `+revisionColumns+` from revisions where id = ?`, id))
}

func (s *Store) ListRevisions(ctx context.Context, versionID string) ([]domain.Revision, error) {
	rows, err := s.q.QueryContext(ctx, `select `+revisionColumns+` from revisions where version_id = ? order by replaced_at desc`, versionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Revision
	for rows.Next() {
		r, err := scanRevision(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

func (s *Store) DeleteRevisionsBefore(ctx context.Context, t time.Time) error {
	_, err := s.q.ExecContext(ctx, `delete from revisions where replaced_at < ?`, sqlitex.FormatTime(t))
	return err
}

func (s *Store) AddBlobRefs(ctx context.Context, artifactID string, refs []store.BlobRef) error {
	for _, r := range refs {
		if _, err := s.q.ExecContext(ctx, `insert into blob_refs (artifact_id, hash, size) values (?, ?, ?) on conflict do nothing`,
			artifactID, r.Hash, r.Size); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ArtifactStorageBytes(ctx context.Context, artifactID string) (int64, error) {
	var n int64
	err := s.q.QueryRowContext(ctx, `select coalesce(sum(size), 0) from blob_refs where artifact_id = ?`, artifactID).Scan(&n)
	return n, err
}

func (s *Store) BlobReferenced(ctx context.Context, hash string) (bool, error) {
	var n int
	err := s.q.QueryRowContext(ctx, `select count(*) from blob_refs where hash = ?`, hash).Scan(&n)
	return n > 0, err
}
