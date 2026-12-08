package sqlite

import (
	"context"
	"database/sql"
	"strings"

	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/sqlitex"
)

const groupSelect = `select g.id, g.name, g.description, g.created_at,
	coalesce((select group_concat(user_id, ',') from group_members m where m.group_id = g.id), '') from groups g`

func scanGroup(r scanner) (*domain.Group, error) {
	var g domain.Group
	var created, members string
	if err := r.Scan(&g.ID, &g.Name, &g.Description, &created, &members); err != nil {
		return nil, notFound(err)
	}
	g.CreatedAt = sqlitex.ParseTime(created)
	g.MemberIDs = splitList(members)
	return &g, nil
}

func splitList(s string) []string {
	if s == "" {
		return []string{}
	}
	return strings.Split(s, ",")
}

func (s *Store) ListGroups(ctx context.Context) ([]domain.Group, error) {
	rows, err := s.q.QueryContext(ctx, groupSelect+` order by g.name collate nocase`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Group{}
	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *g)
	}
	return out, rows.Err()
}

func (s *Store) GetGroup(ctx context.Context, id string) (*domain.Group, error) {
	return scanGroup(s.q.QueryRowContext(ctx, groupSelect+` where g.id = ?`, id))
}

func (s *Store) CreateGroup(ctx context.Context, g *domain.Group) error {
	_, err := s.q.ExecContext(ctx, `insert into groups (id, name, description, created_at) values (?, ?, ?, ?)`,
		g.ID, g.Name, g.Description, sqlitex.FormatTime(g.CreatedAt))
	return err
}

func (s *Store) UpdateGroup(ctx context.Context, g *domain.Group) error {
	res, err := s.q.ExecContext(ctx, `update groups set name = ?, description = ? where id = ?`, g.Name, g.Description, g.ID)
	if err != nil {
		return err
	}
	return affected(res)
}

func (s *Store) DeleteGroup(ctx context.Context, id string) error {
	if _, err := s.q.ExecContext(ctx, `delete from artifact_grants where subject_type = 'group' and subject_id = ?`, id); err != nil {
		return err
	}
	res, err := s.q.ExecContext(ctx, `delete from groups where id = ?`, id)
	if err != nil {
		return err
	}
	return affected(res)
}

func (s *Store) SetGroupMembers(ctx context.Context, groupID string, userIDs []string) error {
	if _, err := s.q.ExecContext(ctx, `delete from group_members where group_id = ?`, groupID); err != nil {
		return err
	}
	for _, id := range userIDs {
		if _, err := s.q.ExecContext(ctx, `insert into group_members (group_id, user_id) values (?, ?) on conflict do nothing`, groupID, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SetArtifactGrants(ctx context.Context, artifactID string, grants []domain.Grant) error {
	if _, err := s.q.ExecContext(ctx, `delete from artifact_grants where artifact_id = ?`, artifactID); err != nil {
		return err
	}
	for _, g := range grants {
		if _, err := s.q.ExecContext(ctx, `insert into artifact_grants (artifact_id, subject_type, subject_id, role) values (?, ?, ?, ?)
			on conflict do update set role = excluded.role`, artifactID, g.Type, g.ID, g.Role); err != nil {
			return err
		}
	}
	return nil
}

func affected(res sql.Result) error {
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}
