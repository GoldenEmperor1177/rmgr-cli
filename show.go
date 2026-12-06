package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"time"
)

type project struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Author    string `json:"author"`
	ReadOnly  int    `json:"readOnly"`
	Done      int    `json:"done"`
	Points    int    `json:"points"`
	Completed int    `json:"completed"`
	Status    string `json:"status"`
	Members   int    `json:"members"`
}

// resolveProject accepts an id or a unique part of a project's name.
func resolveProject(ctx *context, ref string) (int, error) {
	if id, err := positiveID(ref); err == nil {
		return id, nil
	}
	var out struct{ Projects []project }
	if err := ctx.call("GET", "/api/v1/projects", nil, &out); err != nil {
		return 0, err
	}
	var matches []project
	for _, p := range out.Projects {
		if strings.EqualFold(p.Name, ref) {
			return p.ID, nil
		}
		if strings.Contains(strings.ToLower(p.Name), strings.ToLower(ref)) {
			matches = append(matches, p)
		}
	}
	switch len(matches) {
	case 0:
		return 0, &apiError{status: 404, code: "not_found", message: fmt.Sprintf("no project of yours matches %q", ref)}
	case 1:
		return matches[0].ID, nil
	}
	names := make([]string, len(matches))
	for i, m := range matches {
		names[i] = fmt.Sprintf("%d %s", m.ID, m.Name)
	}
	return 0, fmt.Errorf("%q matches several projects; use the id:\n  %s", ref, strings.Join(names, "\n  "))
}

func projectArg(ctx *context, p *parsed, usage string, extra int) (int, error) {
	if len(p.args) < 1 || len(p.args) > 1+extra {
		return 0, fmt.Errorf("usage: rmgr %s", usage)
	}
	return resolveProject(ctx, p.args[0])
}

func printProjects(projects []project) {
	t := newTable("ID", "PROJECT", "TYPE", "PROGRESS", "POINTS", "STATUS")
	for _, p := range projects {
		t.row(p.ID, p.Name, typeName(p.Type), bar(p.Done), fmt.Sprintf("%d/%d", p.Completed, p.Points), p.Status)
	}
	t.print()
}

func cmdDashboard(ctx *context, args []string) error {
	if len(args) > 0 {
		return errors.New("usage: rmgr dashboard")
	}
	var out struct {
		Stats struct {
			Projects, InProgress, Complete, PointsDone, Points, Average int
		}
		Projects []project
	}
	if done, err := ctx.get("/api/v1/dashboard", &out); done || err != nil {
		return err
	}
	s := out.Stats
	fmt.Printf("Projects %d   In progress %d   Complete %d   Points done %d of %d   Average %d%%\n\n", s.Projects, s.InProgress, s.Complete, s.PointsDone, s.Points, s.Average)
	printProjects(out.Projects)
	return nil
}

func cmdProjects(ctx *context, args []string) error {
	p, err := parseFlags(args, []string{"type"}, nil)
	if err != nil {
		return err
	}
	if err := p.need(0, commands["projects"].usage); err != nil {
		return err
	}
	kind := p.values["type"]
	if kind != "" && kind != "client" && kind != "experimental" {
		return errors.New("--type is client or experimental")
	}
	var out struct {
		Projects []project `json:"projects"`
	}
	if err := ctx.call("GET", "/api/v1/projects", nil, &out); err != nil {
		return err
	}
	if kind != "" {
		kept := out.Projects[:0]
		for _, pr := range out.Projects {
			if pr.Type == kind {
				kept = append(kept, pr)
			}
		}
		out.Projects = kept
	}
	if ctx.json {
		printJSON(out)
		return nil
	}
	if len(out.Projects) == 0 {
		fmt.Println("No projects yet.")
		return nil
	}
	printProjects(out.Projects)
	return nil
}

type pointRow struct {
	Position  int     `json:"position"`
	ID        int     `json:"id"`
	Title     string  `json:"title"`
	Percent   float64 `json:"percent"`
	DueLabel  string  `json:"dueLabel"`
	By        string  `json:"by"`
	At        string  `json:"at"`
	Subpoints []struct {
		ID         int    `json:"id"`
		Title      string `json:"title"`
		AssigneeID int    `json:"assigneeId"`
		Assignee   string `json:"assignee"`
		Done       bool   `json:"done"`
		By         string `json:"by"`
		At         string `json:"at"`
	} `json:"subpoints"`
}

type projectDetail struct {
	Project   project
	YouManage bool `json:"youManage"`
	Points    []pointRow
	Members   []struct {
		ID           int    `json:"id"`
		Name         string `json:"name"`
		ProjectAdmin bool   `json:"projectAdmin"`
	}
}

func loadProject(ctx *context, args []string, usage string) (*projectDetail, bool, error) {
	p, err := parseFlags(args, nil, nil)
	if err != nil {
		return nil, true, err
	}
	id, err := projectArg(ctx, p, usage, 0)
	if err != nil {
		return nil, true, err
	}
	var out projectDetail
	done, err := ctx.get(fmt.Sprintf("/api/v1/projects/%d", id), &out)
	return &out, done, err
}

func printPoints(d *projectDetail) { printPointRows(d.Points) }

// Sub-points follow their point, indented, with the id that "rmgr sub" takes.
func printPointRows(points []pointRow) {
	if len(points) == 0 {
		fmt.Println("No points yet.")
		return
	}
	t := newTable("#", "ID", "", "POINT", "SHARE", "DUE", "DONE BY")
	for _, pt := range points {
		mark, by := "[ ]", "-"
		if pt.At != "" {
			mark, by = "[x]", fmt.Sprintf("%s, %s", pt.By, pt.At)
		}
		title := pt.Title
		if n := len(pt.Subpoints); n > 0 {
			done := 0
			for _, s := range pt.Subpoints {
				if s.Done {
					done++
				}
			}
			title = fmt.Sprintf("%s (%d/%d)", title, done, n)
		}
		t.row(pt.Position, pt.ID, mark, title, fmt.Sprintf("%.1f%%", pt.Percent), orDash(pt.DueLabel), by)
		for _, s := range pt.Subpoints {
			mark, by := "[ ]", "-"
			if s.Done {
				mark, by = "[x]", fmt.Sprintf("%s, %s", s.By, s.At)
			}
			who := "anyone"
			if s.Assignee != "" {
				who = s.Assignee
			}
			t.row("", fmt.Sprintf("  s%d", s.ID), mark, fmt.Sprintf("  %s (for %s)", s.Title, who), "", "", by)
		}
	}
	t.print()
}

func printMembers(d *projectDetail) {
	if len(d.Members) == 0 {
		fmt.Println("No members yet.")
		return
	}
	t := newTable("ID", "MEMBER", "")
	for _, m := range d.Members {
		role := ""
		if m.ProjectAdmin {
			role = "project manager"
		}
		t.row(m.ID, m.Name, role)
	}
	t.print()
}

func cmdProject(ctx *context, args []string) error {
	if len(args) > 0 && (args[0] == "new" || args[0] == "rename" || args[0] == "rm" || args[0] == "type" || args[0] == "status" || args[0] == "readonly") {
		return projectAction(ctx, args[0], args[1:])
	}
	d, done, err := loadProject(ctx, args, commands["project"].usage)
	if done || err != nil {
		return err
	}
	p := d.Project
	fmt.Printf("%s  (id %d, %s)\n%s   %d of %d points   %s\n", p.Name, p.ID, typeName(p.Type), bar(p.Done), p.Completed, p.Points, p.Status)
	if p.Author != "" {
		fmt.Println("Created by", p.Author)
	}
	if p.ReadOnly != 0 {
		fmt.Println("Read-only: nobody can change this project until the platform admin switches it off.")
	}
	if d.YouManage {
		fmt.Println("You manage this project.")
	}
	fmt.Println("\nPoints")
	printPoints(d)
	fmt.Println("\nMembers")
	printMembers(d)
	return nil
}

func cmdMembers(ctx *context, args []string) error {
	d, done, err := loadProject(ctx, args, commands["members"].usage)
	if done || err != nil {
		return err
	}
	printMembers(d)
	return nil
}

func cmdHistory(ctx *context, args []string) error {
	p, err := parseFlags(args, []string{"n", "before"}, nil)
	if err != nil {
		return err
	}
	id, err := projectArg(ctx, p, commands["history"].usage, 0)
	if err != nil {
		return err
	}
	limit, err := p.number("n", 100)
	if err != nil {
		return err
	}
	type entry struct {
		ID     int    `json:"id"`
		Kind   string `json:"kind"`
		Detail string `json:"detail"`
		Actor  string `json:"actor"`
		Day    string `json:"day"`
		Time   string `json:"time"`
	}
	var all []entry
	before := p.values["before"]
	for len(all) < limit {
		path := fmt.Sprintf("/api/v1/projects/%d/history", id)
		if before != "" {
			n, err := positiveID(before)
			if err != nil {
				return err
			}
			path += fmt.Sprintf("?before=%d", n)
		}
		var out struct{ Entries []entry }
		if err := ctx.call("GET", path, nil, &out); err != nil {
			return err
		}
		all = append(all, out.Entries...)
		if len(out.Entries) == 0 {
			break
		}
		before = fmt.Sprint(out.Entries[len(out.Entries)-1].ID)
	}
	if len(all) > limit {
		all = all[:limit]
	}
	if ctx.json {
		printJSON(map[string]any{"entries": all})
		return nil
	}
	if len(all) == 0 {
		fmt.Println("No history yet.")
		return nil
	}
	day := ""
	for _, e := range all {
		if e.Day != day {
			day = e.Day
			fmt.Printf("\n%s\n", day)
		}
		fmt.Printf("  %s  %-8s %s: %s\n", e.Time, oneLine(e.Kind), oneLine(orDash(e.Actor)), oneLine(e.Detail))
	}
	fmt.Printf("\nOlder entries: rmgr history %d --before %d\n", id, all[len(all)-1].ID)
	return nil
}

func cmdBoard(ctx *context, args []string) error {
	if len(args) > 0 && args[0] == "rm" {
		return boardItem(ctx, "rm", args[1:])
	}
	p, err := parseFlags(args, nil, nil)
	if err != nil {
		return err
	}
	id, err := projectArg(ctx, p, commands["board"].usage, 1)
	if err != nil {
		return err
	}
	kind := ""
	if len(p.args) == 2 {
		kind = strings.TrimSuffix(strings.ToLower(p.args[1]), "s")
		if kind != "notice" && kind != "task" && kind != "goal" {
			return errors.New("the board has notice, task and goal")
		}
	}
	var out struct {
		Items []struct {
			ID       int    `json:"id"`
			Kind     string `json:"kind"`
			Body     string `json:"body"`
			Done     bool   `json:"done"`
			Author   string `json:"author"`
			At       string `json:"at"`
			DueLabel string `json:"dueLabel"`
		}
	}
	if err := ctx.call("GET", fmt.Sprintf("/api/v1/projects/%d/board", id), nil, &out); err != nil {
		return err
	}
	items := out.Items[:0]
	for _, i := range out.Items {
		if kind == "" || i.Kind == kind {
			items = append(items, i)
		}
	}
	if ctx.json {
		printJSON(map[string]any{"items": items})
		return nil
	}
	for _, k := range []string{"notice", "task", "goal"} {
		if kind != "" && k != kind {
			continue
		}
		fmt.Printf("%ss\n", strings.ToUpper(k[:1])+k[1:])
		t := newTable("  ID", "", "TEXT", "DUE", "BY")
		n := 0
		for _, i := range items {
			if i.Kind != k {
				continue
			}
			mark := "[ ]"
			if k == "notice" {
				mark = " - "
			} else if i.Done {
				mark = "[x]"
			}
			t.row(fmt.Sprintf("  %d", i.ID), mark, i.Body, orDash(i.DueLabel), fmt.Sprintf("%s, %s", orDash(i.Author), i.At))
			n++
		}
		if n == 0 {
			fmt.Println("  none")
		} else {
			t.print()
		}
		fmt.Println()
	}
	return nil
}

type message struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Body string `json:"body"`
	At   string `json:"at"`
}

func printMessage(m message) {
	fmt.Printf("%s  %s\n  %s\n", oneLine(m.At), oneLine(m.Name), strings.ReplaceAll(clean(m.Body), "\n", "\n  "))
}

func cmdChat(ctx *context, args []string) error {
	p, err := parseFlags(args, []string{"n", "before"}, []string{"follow", "f"})
	if err != nil {
		return err
	}
	id, err := projectArg(ctx, p, commands["chat"].usage, 0)
	if err != nil {
		return err
	}
	limit, err := p.number("n", 50)
	if err != nil {
		return err
	}
	// Pages come newest-last, 50 at a time; fetch back until enough are collected.
	var all []message
	before := p.values["before"]
	for len(all) < limit {
		path := fmt.Sprintf("/api/v1/projects/%d/chat", id)
		if before != "" {
			n, err := positiveID(before)
			if err != nil {
				return err
			}
			path += fmt.Sprintf("?before=%d", n)
		}
		var out struct{ Messages []message }
		if err := ctx.call("GET", path, nil, &out); err != nil {
			return err
		}
		all = append(out.Messages, all...)
		if len(out.Messages) == 0 {
			break
		}
		before = fmt.Sprint(out.Messages[0].ID)
	}
	if len(all) > limit {
		all = all[len(all)-limit:]
	}
	follow := p.bools["follow"] || p.bools["f"]
	if ctx.json && !follow {
		printJSON(map[string]any{"messages": all})
		return nil
	}
	for _, m := range all {
		if ctx.json {
			printJSON(m)
		} else {
			printMessage(m)
		}
	}
	if !follow {
		if len(all) == 0 {
			fmt.Println("No messages yet.")
		}
		return nil
	}
	last := 0
	if len(all) > 0 {
		last = all[len(all)-1].ID
	}
	if !ctx.json {
		fmt.Println("-- following; Ctrl-C to stop --")
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return nil
		case <-tick.C:
		}
		var out struct{ Messages []message }
		if err := ctx.call("GET", fmt.Sprintf("/api/v1/projects/%d/chat?after=%d", id, last), nil, &out); err != nil {
			return err
		}
		for _, m := range out.Messages {
			if ctx.json {
				printJSON(m)
			} else {
				printMessage(m)
			}
			last = m.ID
		}
	}
}

func cmdCalendar(ctx *context, args []string) error {
	p, err := parseFlags(args, []string{"from", "to"}, []string{"org"})
	if err != nil {
		return err
	}
	if err := p.need(0, commands["calendar"].usage); err != nil {
		return err
	}
	q := url.Values{}
	for _, k := range []string{"from", "to"} {
		if v := p.values[k]; v != "" {
			q.Set(k, v)
		}
	}
	if p.bools["org"] {
		q.Set("scope", "org")
	}
	var out struct {
		From, To string
		Entries  []struct {
			Kind, Title, Due, Project, Time string
			ID                              int
			Done                            int
		}
	}
	if done, err := ctx.get("/api/v1/calendar?"+q.Encode(), &out); done || err != nil {
		return err
	}
	fmt.Printf("%s to %s\n", out.From, out.To)
	if len(out.Entries) == 0 {
		fmt.Println("Nothing dated in this range.")
		return nil
	}
	t := newTable("DATE", "TIME", "", "KIND", "TITLE", "PROJECT")
	for _, e := range out.Entries {
		mark := "[ ]"
		if e.Done != 0 {
			mark = "[x]"
		}
		t.row(e.Due, orDash(e.Time), mark, e.Kind, e.Title, orDash(e.Project))
	}
	t.print()
	return nil
}

func cmdReminders(ctx *context, args []string) error {
	p, err := parseFlags(args, nil, []string{"org"})
	if err != nil {
		return err
	}
	if err := p.need(0, commands["reminders"].usage); err != nil {
		return err
	}
	path := "/api/v1/reminders"
	if p.bools["org"] {
		path += "?scope=org"
	}
	var out struct {
		Reminders []struct {
			ID                                    int
			Title, Description, Due, Time, Author string
			Recipients                            string
			Done, ForEveryone                     bool
		}
	}
	if done, err := ctx.get(path, &out); done || err != nil {
		return err
	}
	if len(out.Reminders) == 0 {
		fmt.Println("No reminders.")
		return nil
	}
	headers := []string{"ID", "", "DUE", "TIME", "TITLE", "NOTE"}
	if p.bools["org"] {
		headers = append(headers, "BY", "TO")
	}
	t := newTable(headers...)
	for _, r := range out.Reminders {
		mark := "[ ]"
		if r.Done {
			mark = "[x]"
		}
		cells := []any{r.ID, mark, orDash(r.Due), orDash(r.Time), r.Title, r.Description}
		if p.bools["org"] {
			to := "everyone"
			if !r.ForEveryone {
				to = r.Recipients
			}
			cells = append(cells, r.Author, to)
		}
		t.row(cells...)
	}
	t.print()
	return nil
}

func cmdNotes(ctx *context, args []string) error {
	if len(args) > 0 {
		return errors.New("usage: rmgr notes")
	}
	var out struct {
		Notes []struct {
			ID    int
			Title string
		}
	}
	if done, err := ctx.get("/api/v1/notes", &out); done || err != nil {
		return err
	}
	if len(out.Notes) == 0 {
		fmt.Println("No notes yet.")
		return nil
	}
	t := newTable("ID", "TITLE")
	for _, n := range out.Notes {
		t.row(n.ID, n.Title)
	}
	t.print()
	return nil
}

func showNote(ctx *context, ref string) error {
	id, err := positiveID(ref)
	if err != nil {
		return err
	}
	var out struct {
		Note struct {
			ID             int
			Title, Content string
		}
	}
	if err := ctx.call("GET", fmt.Sprintf("/api/v1/notes/%d", id), nil, &out); err != nil {
		return err
	}
	text := htmlToText(out.Note.Content)
	if ctx.json {
		printJSON(map[string]any{"id": out.Note.ID, "title": out.Note.Title, "text": text, "html": out.Note.Content})
		return nil
	}
	fmt.Printf("%s\n\n%s\n", oneLine(out.Note.Title), text)
	return nil
}

func cmdUsers(ctx *context, args []string) error {
	if len(args) > 0 {
		return errors.New("usage: rmgr users")
	}
	var out struct {
		Users []struct {
			ID                int
			Name, Email, Role string
			Active, Sales     bool
		}
	}
	if done, err := ctx.get("/api/v1/users", &out); done || err != nil {
		return err
	}
	t := newTable("ID", "NAME", "EMAIL", "ROLE", "SALES", "STATUS")
	for _, u := range out.Users {
		status := "active"
		if !u.Active {
			status = "deactivated"
		}
		sales := "-"
		if u.Role == "admin" || u.Sales {
			sales = "yes"
		}
		t.row(u.ID, u.Name, orDash(u.Email), roleName(u.Role), sales, status)
	}
	t.print()
	return nil
}

func cmdPeople(ctx *context, args []string) error {
	if len(args) > 1 {
		return errors.New("usage: rmgr people [search]")
	}
	path := "/api/v1/people"
	if len(args) == 1 {
		path += "?q=" + url.QueryEscape(args[0])
	}
	var out struct {
		People []struct {
			ID          int
			Name, Email string
		}
	}
	if done, err := ctx.get(path, &out); done || err != nil {
		return err
	}
	if len(out.People) == 0 {
		fmt.Println("Nobody matches.")
		return nil
	}
	t := newTable("ID", "NAME", "EMAIL")
	for _, u := range out.People {
		t.row(u.ID, u.Name, u.Email)
	}
	t.print()
	return nil
}

func typeName(t string) string {
	if t == "experimental" {
		return "Experimental"
	}
	return "Client"
}
