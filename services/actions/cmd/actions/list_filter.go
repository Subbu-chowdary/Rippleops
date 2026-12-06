package main

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// The activity list, filtered and paged on the server so an organisation with thousands of work orders is not cut
// off at the newest 200 and the browser never filters what it was not sent.
//
// Query: q (text in id, machine, assignee, task, work order number), group (awaiting, done or attention), machine,
// assignee, from and to (dates, YYYY-MM-DD, inclusive), limit (default and most 200) and before (the next_before of
// the previous page).

const maxListLimit = 200

var dateRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

type listQuery struct {
	Q, Group, Machine, Assignee, From, To, Before string
	Limit                                         int
}

type listResult struct {
	Proposals []proposal `json:"proposals"`
	// Total matches every filter, ignoring paging. Counts matches every filter except group, for the status tabs.
	Total  int            `json:"total"`
	Counts map[string]int `json:"counts"`
	// Machines and Assignees are what this caller may filter by: taken from everything they can see, not the page.
	Machines   []string `json:"machines"`
	Assignees  []string `json:"assignees"`
	NextBefore string   `json:"next_before,omitempty"`
}

func parseListQuery(v url.Values) (listQuery, error) {
	q := listQuery{
		Q:        strings.ToLower(strings.TrimSpace(v.Get("q"))),
		Group:    strings.TrimSpace(v.Get("group")),
		Machine:  strings.TrimSpace(v.Get("machine")),
		Assignee: strings.TrimSpace(v.Get("assignee")),
		From:     strings.TrimSpace(v.Get("from")),
		To:       strings.TrimSpace(v.Get("to")),
		Before:   strings.TrimSpace(v.Get("before")),
		Limit:    maxListLimit,
	}
	switch q.Group {
	case "", "all", "awaiting", "done", "attention":
		if q.Group == "all" {
			q.Group = ""
		}
	default:
		return q, fmt.Errorf("group must be awaiting, done or attention")
	}
	for name, d := range map[string]string{"from": q.From, "to": q.To} {
		if d != "" && !dateRE.MatchString(d) {
			return q, fmt.Errorf("%s must be a date like 2026-12-31", name)
		}
	}
	if q.Before != "" && !strings.Contains(q.Before, "|") {
		return q, fmt.Errorf("before is not a cursor from a previous page")
	}
	if s := v.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			return q, fmt.Errorf("limit must be a positive number")
		}
		if n < maxListLimit {
			q.Limit = n
		}
	}
	return q, nil
}

// statusGroup is the console's grouping of a proposal's status: awaiting, done, or needs attention.
func statusGroup(p proposal) string {
	switch p.Status {
	case statusSucceeded:
		return "done"
	case statusFailed, statusUnknownOutcome, statusCompensationReq:
		return "attention"
	default:
		return "awaiting"
	}
}

func (q listQuery) matches(p proposal, ignoreGroup bool) bool {
	if !ignoreGroup && q.Group != "" && statusGroup(p) != q.Group {
		return false
	}
	if q.Machine != "" && !strings.EqualFold(p.MachineCode, q.Machine) {
		return false
	}
	if q.Assignee != "" && !strings.EqualFold(p.Assignee, q.Assignee) {
		return false
	}
	if day := dayOfCreated(p.CreatedAt); day != "" {
		if q.From != "" && day < q.From {
			return false
		}
		if q.To != "" && day > q.To {
			return false
		}
	} else if q.From != "" || q.To != "" {
		return false // no date, so it cannot be inside a date range
	}
	if q.Q != "" {
		hit := false
		for _, f := range []string{p.ID, p.MachineCode, p.Assignee, p.Description, p.ExternalID} {
			if strings.Contains(strings.ToLower(f), q.Q) {
				hit = true
				break
			}
		}
		if !hit {
			return false
		}
	}
	return true
}

func dayOfCreated(s string) string {
	if len(s) >= 10 && dateRE.MatchString(s[:10]) {
		return s[:10]
	}
	return ""
}

func cursorOf(p proposal) string { return p.CreatedAt + "|" + p.ID }

// older reports whether p sorts after the cursor in newest-first order (created, then id, both descending).
func older(p proposal, cursor string) bool {
	created, id, _ := strings.Cut(cursor, "|")
	if p.CreatedAt != created {
		return p.CreatedAt < created
	}
	return p.ID < id
}

func filterProposals(all []proposal, q listQuery) listResult {
	sorted := sortedProposals(all, 0)
	res := listResult{Counts: map[string]int{"all": 0, "awaiting": 0, "done": 0, "attention": 0}, Proposals: []proposal{}, Machines: []string{}, Assignees: []string{}}
	machines, people := map[string]bool{}, map[string]bool{}
	var matched []proposal
	for _, p := range sorted {
		if p.MachineCode != "" {
			machines[p.MachineCode] = true
		}
		if p.Assignee != "" {
			people[p.Assignee] = true
		}
		if !q.matches(p, true) {
			continue
		}
		res.Counts["all"]++
		res.Counts[statusGroup(p)]++
		if q.matches(p, false) {
			matched = append(matched, p)
		}
	}
	for m := range machines {
		res.Machines = append(res.Machines, m)
	}
	for a := range people {
		res.Assignees = append(res.Assignees, a)
	}
	sort.Strings(res.Machines)
	sort.Strings(res.Assignees)
	res.Total = len(matched)
	for _, p := range matched {
		if q.Before != "" && !older(p, q.Before) {
			continue
		}
		if len(res.Proposals) == q.Limit {
			res.NextBefore = cursorOf(res.Proposals[len(res.Proposals)-1])
			break
		}
		res.Proposals = append(res.Proposals, p)
	}
	return res
}
