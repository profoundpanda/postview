package access

import "github.com/profoundpanda/postview/internal/domain"

// DeletedRule closes archived artifacts to everything except managing them.
var DeletedRule = RuleFunc(func(p Principal, action Action, a *domain.Artifact) Decision {
	if a.DeletedAt != nil && action != Manage {
		return Deny
	}
	return Abstain
})

var AdminRule = RuleFunc(func(p Principal, _ Action, _ *domain.Artifact) Decision {
	if p.User.IsAdmin() {
		return Allow
	}
	return Abstain
})

var OwnerRule = RuleFunc(func(p Principal, _ Action, a *domain.Artifact) Decision {
	if p.User != nil && p.User.ID == a.OwnerID {
		return Allow
	}
	return Abstain
})

var LevelRule = RuleFunc(func(p Principal, action Action, a *domain.Artifact) Decision {
	switch action {
	case View:
		switch a.Access {
		case domain.AccessPublic:
			return Allow
		case domain.AccessPublicPassword:
			if p.Authenticated() || p.Unlocked[a.ID] {
				return Allow
			}
		case domain.AccessInternalView, domain.AccessInternalWrite:
			if p.Authenticated() {
				return Allow
			}
		}
	case Write:
		if a.Access == domain.AccessInternalWrite && p.Authenticated() {
			return Allow
		}
	}
	return Abstain
})

// GrantRule lets the people and groups an artifact is shared with view it, or
// also write to it with a write grant. Managing stays with owners and admins.
var GrantRule = RuleFunc(func(p Principal, action Action, a *domain.Artifact) Decision {
	if p.User == nil || action == Manage {
		return Abstain
	}
	for _, g := range a.Grants {
		holds := (g.Type == domain.SubjectUser && g.ID == p.User.ID) || (g.Type == domain.SubjectGroup && p.User.InGroup(g.ID))
		if holds && (action == View || g.Role == domain.GrantWrite) {
			return Allow
		}
	}
	return Abstain
})
