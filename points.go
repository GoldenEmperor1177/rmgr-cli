package main

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
)

// foundPoint is a point from the search across every project and lead you can see.
type foundPoint struct {
	ID    int `json:"id"`
	Owner struct {
		Kind string `json:"kind"`
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"owner"`
	Title     string  `json:"title"`
	Share     float64 `json:"share"`
	Due       string  `json:"due"`
	Overdue   bool    `json:"overdue"`
	Done      bool    `json:"done"`
	By        string  `json:"by"`
	At        string  `json:"at"`
	Subpoints []struct {
		ID       int    `json:"id"`
		Title    string `json:"title"`
		Assignee string `json:"assignee"`
		Done     bool   `json:"done"`
	} `json:"subpoints"`
}

// cmdPoints lists one project's points, or, with filters or none, checks points everywhere.
func cmdPoints(ctx *context, args []string) error {
	if len(args) > 0 && args[0] == "summary" {
		return pointsSummary(ctx, args[1:])
	}
	p, err := parseFlags(args, []string{"for", "project", "lead", "n"}, []string{"overdue", "today", "week", "no-date", "done", "all", "unassigned", "projects", "leads"})
	if err != nil {
		return err
	}
	filtered := len(p.values) > 0 || len(p.bools) > 0
	// The old form: rmgr points P, a single project's full list.
	if len(p.args) == 1 && !filtered {
		d, done, err := loadProject(ctx, args, commands["points"].usage)
		if done || err != nil {
			return err
		}
		printPoints(d)
		return nil
	}
	if len(p.args) > 0 {
		return fmt.Errorf("usage: rmgr %s", commands["points"].usage)
	}
	q := url.Values{}
	due := ""
	for _, d := range []string{"overdue", "today", "week", "no-date"} {
		if p.bools[d] {
			if due != "" {
				return errors.New("use one of --overdue, --today, --week or --no-date")
			}
			due = d
		}
	}
	if due == "no-date" {
		due = "none"
	}
	if due != "" {
		q.Set("due", due)
	}
	switch {
	case p.bools["done"] && p.bools["all"]:
		return errors.New("use --done or --all, not both")
	case p.bools["done"]:
		q.Set("status", "done")
	case p.bools["all"]:
		q.Set("status", "all")
	}
	switch {
	case p.bools["projects"] && p.bools["leads"]:
		return errors.New("use --projects or --leads, not both")
	case p.bools["projects"]:
		q.Set("scope", "projects")
	case p.bools["leads"]:
		q.Set("scope", "leads")
	}
	if v := p.values["for"]; v != "" {
		q.Set("for", v)
	}
	if p.bools["unassigned"] {
		q.Set("unassigned", "1")
	}
	if v := p.values["project"]; v != "" {
		id, err := resolveProject(ctx, v)
		if err != nil {
			return err
		}
		q.Set("project", strconv.Itoa(id))
	}
	if v := p.values["lead"]; v != "" {
		id, err := resolveLead(ctx, v)
		if err != nil {
			return err
		}
		q.Set("lead", strconv.Itoa(id))
	}
	if v := p.values["n"]; v != "" {
		n, err := p.number("n", 100)
		if err != nil {
			return err
		}
		q.Set("limit", strconv.Itoa(n))
	}
	var out struct {
		Points []foundPoint `json:"points"`
		More   bool         `json:"more"`
	}
	if done, err := ctx.get("/api/v1/points?"+q.Encode(), &out); done || err != nil {
		return err
	}
	if len(out.Points) == 0 {
		fmt.Println("No points match.")
		return nil
	}
	t := newTable("ID", "", "POINT", "IN", "SHARE", "DUE", "DONE BY")
	for _, pt := range out.Points {
		mark, by := "[ ]", "-"
		if pt.Done {
			mark, by = "[x]", fmt.Sprintf("%s, %s", pt.By, pt.At)
		}
		due := orDash(pt.Due)
		if pt.Overdue {
			due += " (overdue)"
		}
		title := pt.Title
		if n := len(pt.Subpoints); n > 0 {
			d := 0
			for _, s := range pt.Subpoints {
				if s.Done {
					d++
				}
			}
			title = fmt.Sprintf("%s (%d/%d)", title, d, n)
		}
		in := fmt.Sprintf("%s %d %s", pt.Owner.Kind, pt.Owner.ID, pt.Owner.Name)
		t.row(pt.ID, mark, title, in, fmt.Sprintf("%.1f%%", pt.Share), due, by)
		for _, s := range pt.Subpoints {
			mark := "[ ]"
			if s.Done {
				mark = "[x]"
			}
			who := "anyone"
			if s.Assignee != "" {
				who = s.Assignee
			}
			t.row(fmt.Sprintf("  s%d", s.ID), mark, fmt.Sprintf("  %s (for %s)", s.Title, who), "", "", "", "")
		}
	}
	t.print()
	if out.More {
		fmt.Println("More points match; narrow the filters or raise -n.")
	}
	return nil
}

// pointsSummary counts points per project and lead, and open sub-points per person.
func pointsSummary(ctx *context, args []string) error {
	if len(args) > 0 {
		return errors.New("usage: rmgr points summary")
	}
	var out struct {
		Owners []struct {
			Kind                                                       string
			ID                                                         int
			Name                                                       string
			Points, Done, Open, Overdue, DueWeek, OpenSubs, Unassigned int
		}
		People []struct {
			ID                      int
			Name                    string
			Open, Overdue, DoneWeek int
		}
	}
	if done, err := ctx.get("/api/v1/points/summary", &out); done || err != nil {
		return err
	}
	if len(out.Owners) == 0 {
		fmt.Println("No points yet.")
		return nil
	}
	t := newTable("IN", "ID", "NAME", "DONE", "OPEN", "OVERDUE", "DUE 7 DAYS", "OPEN SUBS", "FOR ANYONE")
	for _, o := range out.Owners {
		t.row(o.Kind, o.ID, o.Name, fmt.Sprintf("%d/%d", o.Done, o.Points), o.Open, o.Overdue, o.DueWeek, o.OpenSubs, o.Unassigned)
	}
	t.print()
	if len(out.People) > 0 {
		fmt.Println()
		t := newTable("ID", "PERSON", "OPEN SUB-POINTS", "UNDER OVERDUE POINTS", "DONE LAST 7 DAYS")
		for _, p := range out.People {
			t.row(p.ID, p.Name, p.Open, p.Overdue, p.DoneWeek)
		}
		t.print()
	}
	return nil
}
