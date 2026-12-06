package auth

import (
	"slices"
	"strings"
)

type GroupRole struct {
	Group string
	Role  Role
}

type RolePolicy struct {
	AdminEmails []string
	GroupRoles  []GroupRole
}

type RoleInputs struct {
	Email        string
	EmailTrusted bool
	Groups       []string
	FirstUser    bool
	Manual       *Role
}

type RoleDecision struct {
	Role   Role
	Source RoleSource
	Group  string
}

func ResolveRole(in RoleInputs, policy RolePolicy) RoleDecision {
	if in.EmailTrusted && policy.listsAdmin(in.Email) {
		return RoleDecision{Role: RoleAdmin, Source: SourceAdminEmails}
	}
	if len(policy.AdminEmails) == 0 && in.FirstUser {
		return RoleDecision{Role: RoleAdmin, Source: SourceFirstUser}
	}
	if d, ok := groupDecision(in.Groups, policy.GroupRoles); ok {
		return d
	}
	if in.Manual != nil {
		return RoleDecision{Role: *in.Manual, Source: SourceManual}
	}
	return RoleDecision{Role: RoleEditor, Source: SourceDefault}
}

type InstallAdminInputs struct {
	Email        string
	EmailTrusted bool
	FirstUser    bool
	Current      RoleSource
}

func ResolveInstallAdmin(in InstallAdminInputs, policy RolePolicy) RoleSource {
	switch {
	case in.EmailTrusted && policy.listsAdmin(in.Email):
		return SourceAdminEmails
	case len(policy.AdminEmails) == 0 && in.FirstUser:
		return SourceFirstUser
	case in.Current == SourceManual:
		return SourceManual
	}
	return ""
}

func (p RolePolicy) listsAdmin(email string) bool {
	return slices.ContainsFunc(p.AdminEmails, func(e string) bool { return strings.EqualFold(e, email) })
}

func groupDecision(groups []string, mapped []GroupRole) (RoleDecision, bool) {
	var best RoleDecision
	for _, gr := range mapped {
		if gr.Role.rank() <= best.Role.rank() || !slices.Contains(groups, gr.Group) {
			continue
		}
		best = RoleDecision{Role: gr.Role, Source: SourceGroup, Group: gr.Group}
	}
	return best, best.Source == SourceGroup
}
