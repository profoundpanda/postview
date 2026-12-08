package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/sqlitex"
	"github.com/profoundpanda/postview/internal/store"
)

const userColumns = `id, email, name, avatar_url, role, created_at, disabled_at`

// IDs contain no commas, so group_concat round-trips them.
const userSelect = `select ` + userColumns + `,
	coalesce((select group_concat(group_id, ',') from group_members m where m.user_id = users.id), '') from users`

func scanUser(r scanner) (*domain.User, error) {
	var u domain.User
	var created string
	var disabled sql.NullString
	var groups string
	if err := r.Scan(&u.ID, &u.Email, &u.Name, &u.AvatarURL, &u.Role, &created, &disabled, &groups); err != nil {
		return nil, notFound(err)
	}
	u.GroupIDs = splitList(groups)
	u.CreatedAt = sqlitex.ParseTime(created)
	u.DisabledAt = sqlitex.ParseTimePtr(disabled)
	return &u, nil
}

func (s *Store) CreateUser(ctx context.Context, u *domain.User) error {
	_, err := s.q.ExecContext(ctx, `insert into users (`+userColumns+`) values (?, ?, ?, ?, ?, ?, ?)`,
		u.ID, u.Email, u.Name, u.AvatarURL, u.Role, sqlitex.FormatTime(u.CreatedAt), sqlitex.FormatTimePtr(u.DisabledAt))
	return err
}

func (s *Store) GetUser(ctx context.Context, id string) (*domain.User, error) {
	return scanUser(s.q.QueryRowContext(ctx, userSelect+` where id = ?`, id))
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	return scanUser(s.q.QueryRowContext(ctx, userSelect+` where email = ?`, email))
}

func (s *Store) ListUsers(ctx context.Context) ([]domain.User, error) {
	rows, err := s.q.QueryContext(ctx, userSelect+` order by created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *u)
	}
	return out, rows.Err()
}

func (s *Store) UpdateUser(ctx context.Context, u *domain.User) error {
	_, err := s.q.ExecContext(ctx, `update users set name = ?, avatar_url = ?, role = ?, disabled_at = ? where id = ?`,
		u.Name, u.AvatarURL, u.Role, sqlitex.FormatTimePtr(u.DisabledAt), u.ID)
	return err
}

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.q.QueryRowContext(ctx, `select count(*) from users`).Scan(&n)
	return n, err
}

func (s *Store) GetIdentity(ctx context.Context, provider, subject string) (*domain.Identity, error) {
	id := domain.Identity{Provider: provider, Subject: subject}
	err := s.q.QueryRowContext(ctx, `select user_id from identities where provider = ? and subject = ?`, provider, subject).Scan(&id.UserID)
	if err != nil {
		return nil, notFound(err)
	}
	return &id, nil
}

func (s *Store) CreateIdentity(ctx context.Context, id domain.Identity) error {
	_, err := s.q.ExecContext(ctx, `insert into identities (provider, subject, user_id) values (?, ?, ?)`, id.Provider, id.Subject, id.UserID)
	return err
}

func (s *Store) CreateSession(ctx context.Context, sess store.Session) error {
	_, err := s.q.ExecContext(ctx, `insert into sessions (token_hash, user_id, created_at, expires_at) values (?, ?, ?, ?)`,
		sess.TokenHash, sess.UserID, sqlitex.FormatTime(sess.CreatedAt), sqlitex.FormatTime(sess.ExpiresAt))
	return err
}

func (s *Store) GetSession(ctx context.Context, tokenHash string) (*store.Session, error) {
	var sess store.Session
	var created, expires string
	err := s.q.QueryRowContext(ctx, `select token_hash, user_id, created_at, expires_at from sessions where token_hash = ?`, tokenHash).
		Scan(&sess.TokenHash, &sess.UserID, &created, &expires)
	if err != nil {
		return nil, notFound(err)
	}
	sess.CreatedAt, sess.ExpiresAt = sqlitex.ParseTime(created), sqlitex.ParseTime(expires)
	return &sess, nil
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.q.ExecContext(ctx, `delete from sessions where token_hash = ?`, tokenHash)
	return err
}

func (s *Store) DeleteUserSessions(ctx context.Context, userID string) error {
	_, err := s.q.ExecContext(ctx, `delete from sessions where user_id = ?`, userID)
	return err
}

func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	_, err := s.q.ExecContext(ctx, `delete from sessions where expires_at < ?`, sqlitex.FormatTime(now))
	return err
}

func (s *Store) UpsertInvite(ctx context.Context, inv domain.Invite) error {
	_, err := s.q.ExecContext(ctx, `insert into invites (email, role, invited_by, created_at) values (?, ?, ?, ?)
		on conflict (email) do update set role = excluded.role, invited_by = excluded.invited_by, created_at = excluded.created_at`,
		inv.Email, inv.Role, nullable(inv.InvitedBy), sqlitex.FormatTime(inv.CreatedAt))
	return err
}

func scanInvite(r scanner) (*domain.Invite, error) {
	var inv domain.Invite
	var by sql.NullString
	var created string
	if err := r.Scan(&inv.Email, &inv.Role, &by, &created); err != nil {
		return nil, notFound(err)
	}
	inv.InvitedBy, inv.CreatedAt = by.String, sqlitex.ParseTime(created)
	return &inv, nil
}

func (s *Store) GetInvite(ctx context.Context, email string) (*domain.Invite, error) {
	return scanInvite(s.q.QueryRowContext(ctx, `select email, role, invited_by, created_at from invites where email = ?`, email))
}

func (s *Store) ListInvites(ctx context.Context) ([]domain.Invite, error) {
	rows, err := s.q.QueryContext(ctx, `select email, role, invited_by, created_at from invites order by created_at desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Invite
	for rows.Next() {
		inv, err := scanInvite(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *inv)
	}
	return out, rows.Err()
}

func (s *Store) DeleteInvite(ctx context.Context, email string) error {
	_, err := s.q.ExecContext(ctx, `delete from invites where email = ?`, email)
	return err
}

func (s *Store) GetSetting(ctx context.Context, key string) (string, bool, error) {
	var v string
	err := s.q.QueryRowContext(ctx, `select value from settings where key = ?`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	return v, err == nil, err
}

func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.q.ExecContext(ctx, `insert into settings (key, value) values (?, ?) on conflict (key) do update set value = excluded.value`, key, value)
	return err
}
