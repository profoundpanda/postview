// Package access decides what a principal may do with an artifact. Decisions are
// made by an ordered chain of rules; the first rule that does not abstain wins and
// the default is to deny.
package access

import "github.com/profoundpanda/postview/internal/domain"

type Action int

const (
	View Action = iota
	Write
	Manage
)

func (a Action) String() string {
	return [...]string{"view", "write", "manage"}[a]
}

// Principal is whoever is making a request. User is nil for anonymous visitors.
type Principal struct {
	User *domain.User
	// Unlocked holds IDs of password-protected artifacts this visitor has unlocked.
	Unlocked map[string]bool
}

func Anonymous() Principal { return Principal{} }

func For(u *domain.User) Principal {
	if !u.Active() {
		return Principal{}
	}
	return Principal{User: u}
}

func (p Principal) Authenticated() bool { return p.User != nil }

func (p Principal) UserID() string {
	if p.User == nil {
		return ""
	}
	return p.User.ID
}

type Decision int

const (
	Abstain Decision = iota
	Allow
	Deny
)

type Rule interface {
	Evaluate(p Principal, action Action, a *domain.Artifact) Decision
}

type RuleFunc func(p Principal, action Action, a *domain.Artifact) Decision

func (f RuleFunc) Evaluate(p Principal, action Action, a *domain.Artifact) Decision {
	return f(p, action, a)
}

type Policy struct{ rules []Rule }

func NewPolicy(rules ...Rule) *Policy { return &Policy{rules: rules} }

// DefaultPolicy is the built-in model: deleted artifacts are closed, admins and
// owners may do anything, the people and groups an artifact is shared with get
// their grant, and everyone else is governed by the artifact's access level.
func DefaultPolicy() *Policy {
	return NewPolicy(DeletedRule, AdminRule, OwnerRule, GrantRule, LevelRule)
}

func (p *Policy) Can(pr Principal, action Action, a *domain.Artifact) bool {
	if a == nil {
		return false
	}
	for _, r := range p.rules {
		switch r.Evaluate(pr, action, a) {
		case Allow:
			return true
		case Deny:
			return false
		}
	}
	return false
}
