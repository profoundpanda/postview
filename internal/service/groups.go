package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/profoundpanda/postview/internal/access"
	"github.com/profoundpanda/postview/internal/domain"
	"github.com/profoundpanda/postview/internal/store"
)

const (
	maxGroupName = 60
	maxGrants    = 200
)

type Groups struct {
	store store.Store
	audit *Auditor
}

func NewGroups(st store.Store, audit *Auditor) *Groups { return &Groups{store: st, audit: audit} }

// List is open to every member, so anyone who manages an artifact can share it with a group.
func (s *Groups) List(ctx context.Context, actor *domain.User) ([]domain.Group, error) {
	if actor == nil {
		return nil, domain.ErrUnauthorized
	}
	return s.store.ListGroups(ctx)
}

type GroupInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func normalizeGroup(in GroupInput) (GroupInput, error) {
	name := strings.Join(strings.Fields(in.Name), " ")
	if name == "" {
		return in, domain.NewError(domain.ErrInvalid, "a group needs a name")
	}
	if len([]rune(name)) > maxGroupName {
		return in, domain.NewError(domain.ErrInvalid, fmt.Sprintf("a group name must be at most %d characters", maxGroupName))
	}
	desc, err := normalizeDescription(in.Description)
	if err != nil {
		return in, err
	}
	return GroupInput{Name: name, Description: desc}, nil
}

func groupNameTaken(ctx context.Context, st store.Store, name, exceptID string) (bool, error) {
	groups, err := st.ListGroups(ctx)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(groups, func(g domain.Group) bool {
		return g.ID != exceptID && strings.EqualFold(g.Name, name)
	}), nil
}

func (s *Groups) Create(ctx context.Context, actor *domain.User, in GroupInput) (*domain.Group, error) {
	if !actor.IsAdmin() {
		return nil, domain.ErrForbidden
	}
	in, err := normalizeGroup(in)
	if err != nil {
		return nil, err
	}
	g := &domain.Group{ID: newID(), Name: in.Name, Description: in.Description, MemberIDs: []string{}, CreatedAt: time.Now()}
	err = s.store.WithTx(ctx, func(tx store.Store) error {
		if taken, err := groupNameTaken(ctx, tx, g.Name, ""); err != nil {
			return err
		} else if taken {
			return domain.NewError(domain.ErrConflict, fmt.Sprintf("there is already a group called %q", g.Name))
		}
		return tx.CreateGroup(ctx, g)
	})
	if err != nil {
		return nil, err
	}
	s.audit.Record(ctx, actor, "group.create", "group", g.ID, map[string]string{"name": g.Name})
	return g, nil
}

func (s *Groups) Update(ctx context.Context, actor *domain.User, id string, in GroupInput) (*domain.Group, error) {
	if !actor.IsAdmin() {
		return nil, domain.ErrForbidden
	}
	in, err := normalizeGroup(in)
	if err != nil {
		return nil, err
	}
	var g *domain.Group
	err = s.store.WithTx(ctx, func(tx store.Store) error {
		if g, err = tx.GetGroup(ctx, id); err != nil {
			return err
		}
		if taken, err := groupNameTaken(ctx, tx, in.Name, id); err != nil {
			return err
		} else if taken {
			return domain.NewError(domain.ErrConflict, fmt.Sprintf("there is already a group called %q", in.Name))
		}
		g.Name, g.Description = in.Name, in.Description
		return tx.UpdateGroup(ctx, g)
	})
	if err != nil {
		return nil, err
	}
	s.audit.Record(ctx, actor, "group.update", "group", g.ID, map[string]string{"name": g.Name})
	return g, nil
}

// Delete also removes every share with the group.
func (s *Groups) Delete(ctx context.Context, actor *domain.User, id string) error {
	if !actor.IsAdmin() {
		return domain.ErrForbidden
	}
	g, err := s.store.GetGroup(ctx, id)
	if err != nil {
		return err
	}
	if err := s.store.DeleteGroup(ctx, id); err != nil {
		return err
	}
	s.audit.Record(ctx, actor, "group.delete", "group", id, map[string]string{"name": g.Name})
	return nil
}

func (s *Groups) SetMembers(ctx context.Context, actor *domain.User, id string, userIDs []string) (*domain.Group, error) {
	if !actor.IsAdmin() {
		return nil, domain.ErrForbidden
	}
	ids := []string{}
	for _, u := range userIDs {
		if u != "" && !slices.Contains(ids, u) {
			ids = append(ids, u)
		}
	}
	var g *domain.Group
	err := s.store.WithTx(ctx, func(tx store.Store) error {
		var err error
		if g, err = tx.GetGroup(ctx, id); err != nil {
			return err
		}
		for _, u := range ids {
			if _, err := tx.GetUser(ctx, u); errors.Is(err, domain.ErrNotFound) {
				return domain.NewError(domain.ErrInvalid, fmt.Sprintf("there is no person with the ID %q", u))
			} else if err != nil {
				return err
			}
		}
		if err := tx.SetGroupMembers(ctx, id, ids); err != nil {
			return err
		}
		g.MemberIDs = ids
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.audit.Record(ctx, actor, "group.members", "group", id, map[string]any{"name": g.Name, "members": len(ids)})
	return g, nil
}

// ShareChange names a person by email or a group by name. Role "none" stops sharing with them.
type ShareChange struct {
	Email string
	Group string
	Role  string
}

// Share changes some of an artifact's grants by email and group name, keeping the rest.
func (s *Artifacts) Share(ctx context.Context, p access.Principal, ref string, changes []ShareChange) (*ArtifactView, error) {
	a, err := s.Find(ctx, ref)
	if err != nil {
		return nil, err
	}
	if !s.policy.Can(p, access.Manage, a) {
		return nil, notVisibleOrForbidden(s.policy, p, a)
	}
	grants := slices.Clone(a.Grants)
	var groups []domain.Group
	for _, c := range changes {
		var g domain.Grant
		switch {
		case c.Email != "" && c.Group != "":
			return nil, domain.NewError(domain.ErrInvalid, "give either an email or a group in each change, not both")
		case c.Email != "":
			u, err := s.store.GetUserByEmail(ctx, strings.ToLower(strings.TrimSpace(c.Email)))
			if errors.Is(err, domain.ErrNotFound) {
				return nil, domain.NewError(domain.ErrInvalid, fmt.Sprintf("nobody with the email %q has signed in yet; they need to sign in once before an artifact can be shared with them", c.Email))
			} else if err != nil {
				return nil, err
			}
			g = domain.Grant{Type: domain.SubjectUser, ID: u.ID}
		case c.Group != "":
			if groups == nil {
				if groups, err = s.store.ListGroups(ctx); err != nil {
					return nil, err
				}
			}
			i := slices.IndexFunc(groups, func(gr domain.Group) bool { return strings.EqualFold(gr.Name, strings.TrimSpace(c.Group)) })
			if i < 0 {
				names := make([]string, 0, len(groups))
				for _, gr := range groups {
					names = append(names, gr.Name)
				}
				if len(names) == 0 {
					return nil, domain.NewError(domain.ErrInvalid, fmt.Sprintf("there is no group %q: no groups have been set up yet; an administrator creates them", c.Group))
				}
				return nil, domain.NewError(domain.ErrInvalid, fmt.Sprintf("there is no group %q; choose from: %s", c.Group, strings.Join(names, ", ")))
			}
			g = domain.Grant{Type: domain.SubjectGroup, ID: groups[i].ID}
		default:
			return nil, domain.NewError(domain.ErrInvalid, "each change needs an email or a group")
		}
		grants = slices.DeleteFunc(grants, func(x domain.Grant) bool { return x.Type == g.Type && x.ID == g.ID })
		switch c.Role {
		case "none":
		case string(domain.GrantView), string(domain.GrantWrite):
			g.Role = domain.GrantRole(c.Role)
			grants = append(grants, g)
		default:
			return nil, domain.NewError(domain.ErrInvalid, fmt.Sprintf("%q is not a role: use view, write or none", c.Role))
		}
	}
	return s.SetGrants(ctx, p, a.ID, grants)
}
