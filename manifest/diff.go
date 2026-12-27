package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Change is one difference between two permission lists. Key names the entry of a keyed
// field and is empty otherwise; Before is empty for what was added, After for what was removed.
type Change struct{ Field, Key, Before, After string }

// Diff returns the differences between before and after, nil when there are none.
//
// The changes come in the order of the fields, then by key. A list, such as egress, changes by
// each item removed or added, removals first, each sorted; a new order is no change, and a field
// left out equals an empty one. audience.public is "true", or empty when false; visitors.login is
// "aicoded", or the providers sorted and joined by ", ", or "aicoded and <providers>" for a login
// with both, which Parse never returns. A keyed entry changes as a whole, written as text: a data
// source is "present", whatever classes it states, so only adding or removing one is a change; an
// access path's "public", then "; visitor optional" when it recognises visitors, or "visitor",
// then "; roles <rules>" when it has any, or "require <rules>"; then "; guard" or "; shared", and
// then "; calls <names>", when they apply, its lists in written order, and every field of an entry
// that Parse refuses is written too; a served function's "callers <apps>", then "; require
// <rules>" and "; apps" when they apply, its lists sorted; a job's cron. Egress changes by each
// host removed or added, then by each key binding, keyed by its host: "secret <name> in <header>",
// then ` after "<prefix>"` with a prefix, and empty for a host without a key. The functions called
// from another app change one by one, keyed by that app.
func Diff(before, after Manifest) []Change {
	var c changes
	c.value("app", "", before.App, after.App)
	c.value("class", "", before.Class, after.Class)
	c.value("owner", "", before.Owner, after.Owner)
	c.set("audience.internal", "", before.Audience.Internal, after.Audience.Internal)
	c.set("audience.external", "", before.Audience.External, after.Audience.External)
	c.value("audience.public", "", flag(before.Audience.Public), flag(after.Audience.Public))
	bv, av := visitorsOf(before.Visitors), visitorsOf(after.Visitors)
	c.value("visitors.login", "", bv.Login.text(), av.Login.text())
	c.set("visitors.roles", "", bv.Roles, av.Roles)
	c.keyed("data", dataText(before.Data), dataText(after.Data))
	c.keyed("access", accessText(before.Access), accessText(after.Access))
	for _, app := range union(before.Services.Calls, after.Services.Calls) {
		c.set("services.calls", app, before.Services.Calls[app], after.Services.Calls[app])
	}
	c.keyed("services.serves", serveText(before.Services.Serves), serveText(after.Services.Serves))
	c.set("egress", "", before.EgressHosts(), after.EgressHosts())
	c.keyed("egress", bindingText(before.Egress), bindingText(after.Egress))
	c.set("domains.production", "", before.Domains.Production, after.Domains.Production)
	c.set("domains.preview", "", before.Domains.Preview, after.Domains.Preview)
	be, ae := emailOf(before.Email), emailOf(after.Email)
	c.value("email.from", "", be.From, ae.From)
	c.set("email.to_domains", "", be.ToDomains, ae.ToDomains)
	c.keyed("schedule", jobText(before.Schedule), jobText(after.Schedule))
	c.set("settings", "", before.Settings, after.Settings)
	c.set("secrets", "", before.Secrets, after.Secrets)
	c.set("modules", "", before.Modules, after.Modules)
	c.value("size", "", before.Size, after.Size)
	c.value("resources", "", before.Resources, after.Resources)
	c.value("ttl", "", before.TTL, after.TTL)
	return c
}

type changes []Change

func (c *changes) value(field, key, before, after string) {
	if before != after {
		*c = append(*c, Change{field, key, before, after})
	}
}

func (c *changes) set(field, key string, before, after []string) {
	for _, v := range without(before, after) {
		c.value(field, key, v, "")
	}
	for _, v := range without(after, before) {
		c.value(field, key, "", v)
	}
}

func (c *changes) keyed(field string, before, after map[string]string) {
	for _, key := range union(before, after) {
		c.value(field, key, before[key], after[key])
	}
}

// without returns the items of a that are not in b, sorted, each once.
func without(a, b []string) []string {
	seen := make(map[string]bool, len(b))
	for _, v := range b {
		seen[v] = true
	}
	var out []string
	for _, v := range a {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	slices.Sort(out)
	return out
}

// union returns the keys of a and b, sorted, each once.
func union[V any](a, b map[string]V) []string {
	keys := slices.AppendSeq(slices.Collect(maps.Keys(a)), maps.Keys(b))
	slices.Sort(keys)
	return slices.Compact(keys)
}

// flag returns "true" for true and "" for false.
func flag(b bool) string {
	if b {
		return "true"
	}
	return ""
}

func emailOf(e *Email) Email {
	if e == nil {
		return Email{}
	}
	return *e
}

func visitorsOf(v *Visitors) Visitors {
	if v == nil {
		return Visitors{}
	}
	return *v
}

func dataText(ds []Data) map[string]string {
	out := make(map[string]string, len(ds))
	for _, d := range ds {
		out[d.Source] = "present"
	}
	return out
}

func accessText(access map[string]Access) map[string]string {
	out := make(map[string]string, len(access))
	for path, a := range access {
		var parts []string
		if a.Public {
			parts = append(parts, "public")
		}
		if len(a.Require) > 0 || !a.Public && a.Visitor == "" {
			parts = append(parts, "require "+strings.Join(a.Require, ", "))
		}
		switch a.Visitor {
		case "":
		case VisitorRequired:
			parts = append(parts, "visitor")
		default:
			parts = append(parts, "visitor "+a.Visitor)
		}
		if len(a.VisitorRoles) > 0 {
			parts = append(parts, "roles "+strings.Join(a.VisitorRoles, ", "))
		}
		if a.Guard {
			parts = append(parts, "guard")
		}
		if a.Shared {
			parts = append(parts, "shared")
		}
		if len(a.Calls) > 0 {
			parts = append(parts, "calls "+strings.Join(a.Calls, ", "))
		}
		out[path] = strings.Join(parts, "; ")
	}
	return out
}

func serveText(serves map[string]Serve) map[string]string {
	out := make(map[string]string, len(serves))
	for name, s := range serves {
		text := "callers " + strings.Join(without(s.Callers, nil), ", ")
		if len(s.Require) > 0 {
			text += "; require " + strings.Join(without(s.Require, nil), ", ")
		}
		if s.Apps {
			text += "; apps"
		}
		out[name] = text
	}
	return out
}

func bindingText(entries []Egress) map[string]string {
	out := map[string]string{}
	for _, e := range entries {
		if e.Bound() {
			text := fmt.Sprintf("secret %s in %s", e.Secret, e.Header)
			if e.Prefix != "" {
				text += fmt.Sprintf(" after %q", e.Prefix)
			}
			out[e.Host] = text
		}
	}
	return out
}

func jobText(jobs []Job) map[string]string {
	out := make(map[string]string, len(jobs))
	for _, j := range jobs {
		out[j.Name] = j.Cron
	}
	return out
}
