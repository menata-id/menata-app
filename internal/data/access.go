package data

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
)

// Record access: which records of a restricted Machine the request's viewer may see. The caller resolves the declaration into these
// rules; this package knows Field ids and record ids, not what declared them. The filter is part of every record statement's WHERE,
// so a list, a count, a search and a lookup by id agree.
//
// A context carrying no policy is the system's own (a schedule, a recompute, an installer) and reads everything.

// AccessRule restricts one Machine. Either the record names the viewer (GroupFields, PersonFields) or its ParentField points at a
// record of ParentMachine that the viewer may see.
type AccessRule struct {
	GroupFields   []string
	PersonFields  []string
	Roles         []string // Application roles whose holder sees every record
	Application   string   // the Application those roles belong to
	ParentField   string
	ParentMachine string
	// SubjectMachine and SubjectRecord are the Fields naming the record this one is about, of any Machine: it is seen as
	// that record is.
	SubjectMachine string
	SubjectRecord  string
}

// AccessViewer is who is looking.
type AccessViewer struct {
	UserID string
	Groups []string
	Roles  map[string][]string // Application id -> roles held
	All    bool                // sees every record (a Workspace admin)
}

type accessKey struct{}

type accessPolicy struct {
	rules  map[string]AccessRule
	viewer func() AccessViewer
}

// WithAccess returns a context in which records of the Machines in rules are seen only as their rule allows. viewer is asked at most
// once, and only when a restricted Machine is read.
func WithAccess(ctx context.Context, rules map[string]AccessRule, viewer func() AccessViewer) context.Context {
	if len(rules) == 0 {
		return ctx
	}
	return context.WithValue(ctx, accessKey{}, accessPolicy{rules: rules, viewer: sync.OnceValue(viewer)})
}

// accessCondition is the SQL a statement on machineID must also satisfy, without a leading AND; "" when nothing restricts it. The
// workspace id is the statement's own, already among args or appended here.
func accessCondition(ctx context.Context, machineID, workspaceID string, args *[]any) string {
	policy, ok := ctx.Value(accessKey{}).(accessPolicy)
	if !ok {
		return ""
	}
	if _, restricted := policy.rules[machineID]; !restricted {
		return ""
	}
	viewer := policy.viewer()
	if viewer.All {
		return ""
	}
	return policy.condition(viewer, machineID, workspaceID, args, map[string]bool{})
}

// ViewerOf is who the request's record access is judged for; ok is false for the system's own context.
func ViewerOf(ctx context.Context) (AccessViewer, bool) {
	policy, ok := ctx.Value(accessKey{}).(accessPolicy)
	if !ok {
		return AccessViewer{}, false
	}
	return policy.viewer(), true
}

// andAccess is accessCondition as a further conjunct.
func andAccess(ctx context.Context, machineID, workspaceID string, args *[]any) string {
	if c := accessCondition(ctx, machineID, workspaceID, args); c != "" {
		return " AND " + c
	}
	return ""
}

func (p accessPolicy) condition(v AccessViewer, machineID, workspaceID string, args *[]any, seen map[string]bool) string {
	rule := p.rules[machineID]
	bind := func(value any) string {
		*args = append(*args, value)
		return fmt.Sprintf("$%d", len(*args))
	}
	if rule.ParentField != "" {
		// A loop or a parent without a rule cannot be loaded; either would mean "nobody", never "everybody".
		if _, ok := p.rules[rule.ParentMachine]; !ok || seen[machineID] {
			return "FALSE"
		}
		seen[machineID] = true
		inner := p.condition(v, rule.ParentMachine, workspaceID, args, seen)
		if inner == "" {
			return ""
		}
		// Field ids are validated at load, so they are safe inside the JSONB path.
		return fmt.Sprintf("data->>'%s' IN (SELECT id FROM records WHERE machine_id = %s AND workspace_id = %s AND %s)",
			rule.ParentField, bind(rule.ParentMachine), bind(workspaceID), inner)
	}
	if rule.SubjectRecord != "" {
		return p.subjectCondition(v, rule, workspaceID, args)
	}
	for _, role := range rule.Roles {
		if slices.Contains(v.Roles[rule.Application], role) {
			return ""
		}
	}
	var any []string
	if len(v.Groups) > 0 && len(rule.GroupFields) > 0 {
		groups := bind(v.Groups)
		for _, f := range rule.GroupFields {
			any = append(any, fmt.Sprintf("data->>'%s' = ANY(%s)", f, groups))
		}
	}
	if v.UserID != "" && len(rule.PersonFields) > 0 {
		user := bind(v.UserID)
		for _, f := range rule.PersonFields {
			any = append(any, fmt.Sprintf("data->>'%s' = %s", f, user))
		}
	}
	if len(any) == 0 {
		return "FALSE"
	}
	return "(" + strings.Join(any, " OR ") + ")"
}

// subjectCondition lets through what is about an unrestricted Machine, and of a restricted one only what is about a
// record the viewer may see.
func (p accessPolicy) subjectCondition(v AccessViewer, rule AccessRule, workspaceID string, args *[]any) string {
	bind := func(value any) string {
		*args = append(*args, value)
		return fmt.Sprintf("$%d", len(*args))
	}
	// Field ids are the runtime's own or validated at load, so they are safe inside the JSONB path.
	subject := fmt.Sprintf("COALESCE(data->>'%s', '')", rule.SubjectMachine)
	var hidden, seen []string
	for _, id := range slices.Sorted(maps.Keys(p.rules)) {
		if p.rules[id].SubjectRecord != "" {
			continue
		}
		inner := p.condition(v, id, workspaceID, args, map[string]bool{})
		if inner == "" {
			continue
		}
		machine := bind(id)
		hidden = append(hidden, id)
		seen = append(seen, fmt.Sprintf("(%s = %s AND data->>'%s' IN (SELECT id FROM records WHERE machine_id = %s AND workspace_id = %s AND %s))",
			subject, machine, rule.SubjectRecord, machine, bind(workspaceID), inner))
	}
	if len(hidden) == 0 {
		return ""
	}
	return "(" + fmt.Sprintf("%s <> ALL(%s)", subject, bind(hidden)) + " OR " + strings.Join(seen, " OR ") + ")"
}

// AsSystem drops the viewer from a context: for what the runtime computes and guards rather than shows. A total stored on a parent, a
// rule that refuses a delete while other records point at it, or a bound on a sum must count every record, whoever is acting. Never
// use it to answer what a person sees.
func AsSystem(ctx context.Context) context.Context {
	return context.WithValue(ctx, accessKey{}, nil)
}
