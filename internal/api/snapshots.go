package api

import (
	"github.com/rroethof/ansible-ui/internal/store"
	"net/http"
	"slices"
	"strings"
)

type membershipChange struct {
	Name   string   `json:"name"`
	Before []string `json:"before"`
	After  []string `json:"after"`
}
type inventoryDiff struct {
	Added   []string           `json:"added"`
	Removed []string           `json:"removed"`
	Changed []membershipChange `json:"changed"`
	Groups  []membershipChange `json:"groups"`
}

func memberships(groups []store.Membership) (map[string][]string, map[string][]string) {
	hosts := map[string][]string{}
	children := map[string][]string{}
	for _, g := range groups {
		children[g.Name] = g.Children
		for _, h := range g.Hosts {
			hosts[h] = append(hosts[h], g.Name)
		}
	}
	return hosts, children
}

func compareMembership(before, after []store.Membership) inventoryDiff {
	old, parents := memberships(before)
	next, newParents := memberships(after)
	diff := inventoryDiff{Added: []string{}, Removed: []string{}, Changed: []membershipChange{}, Groups: []membershipChange{}}
	for host, groups := range next {
		prev, found := old[host]
		if !found {
			diff.Added = append(diff.Added, host)
		} else if !slices.Equal(prev, groups) {
			diff.Changed = append(diff.Changed, membershipChange{host, prev, groups})
		}
	}
	for host := range old {
		if _, ok := next[host]; !ok {
			diff.Removed = append(diff.Removed, host)
		}
	}
	for group, children := range newParents {
		prev, found := parents[group]
		if !found {
			prev = nil
			children = append([]string{}, children...)
		} else if slices.Equal(prev, children) {
			continue
		} else {
			prev = append([]string{}, prev...)
			children = append([]string{}, children...)
		}
		diff.Groups = append(diff.Groups, membershipChange{group, prev, children})
	}
	for name, children := range parents {
		if _, ok := newParents[name]; !ok {
			diff.Groups = append(diff.Groups, membershipChange{name, append([]string{}, children...), nil})
		}
	}
	slices.Sort(diff.Added)
	slices.Sort(diff.Removed)
	for _, rows := range [][]membershipChange{diff.Changed, diff.Groups} {
		slices.SortFunc(rows, func(a, b membershipChange) int { return strings.Compare(a.Name, b.Name) })
	}
	return diff
}

func (s *Server) inventorySnapshots(w http.ResponseWriter, r *http.Request) {
	if !dailyAccess(w, r) {
		return
	}
	ctx := r.Context()
	id := r.PathValue("id")
	inv, err := s.store.GetInventory(ctx, id)
	if err != nil || projectScope(r) != "" && projectScope(r) != inv.ProjectID {
		writeErr(w, 404, "Inventory unavailable")
		return
	}
	q := r.URL.Query()
	from, to := q.Get("from"), q.Get("to")
	if from == "" && to == "" {
		h, err := s.store.InventoryHistory(ctx, id)
		if err != nil {
			s.handleStoreErr(w, err)
			return
		}
		writeJSON(w, 200, h)
		return
	}
	if from == "" || to == "" || from == to {
		writeErr(w, 400, "Choose two different snapshots")
		return
	}
	a, err := s.store.MembershipAt(ctx, id, from)
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	b, err := s.store.MembershipAt(ctx, id, to)
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	writeJSON(w, 200, compareMembership(a, b))
}
