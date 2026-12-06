package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// today is the date in India, where Resource Manager keeps its times.
func today() string {
	return time.Now().UTC().Add(330 * time.Minute).Format("2006-01-02")
}

// BRM: the platform admin's tickets, each with a Git-style map of connections.

type ticket struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Status      string `json:"status"`
	Summary     string `json:"summary"`
	Connections int    `json:"connections"`
	Lanes       int    `json:"lanes"`
	Last        string `json:"last"`
	Leads       int    `json:"leads"`
	Projects    int    `json:"projects"`
}

type connection struct {
	ID          int    `json:"id"`
	ParentID    int    `json:"parentId"`
	ViaID       int    `json:"viaId"`
	MergeID     int    `json:"mergeId"`
	Lane        string `json:"lane"`
	Label       string `json:"label"`
	Channel     string `json:"channel"`
	Contact     string `json:"contact"`
	ContactType string `json:"contactType"`
	Outcome     string `json:"outcome"`
	Remarks     string `json:"remarks"`
	Project     string `json:"project"`
	ProjectID   int    `json:"projectId"`
	ProjectDone int    `json:"projectDone"`
	Leads       []struct {
		ID     int    `json:"id"`
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"leads"`
	Todos []struct {
		Title    string `json:"title"`
		Done     bool   `json:"done"`
		Assignee string `json:"assignee"`
	} `json:"todos"`
	LinksOut []struct {
		ID       int    `json:"id"`
		TicketID int    `json:"ticketId"`
		Ticket   string `json:"ticket"`
	} `json:"linksOut"`
}

// linkIn is a connection on another record that opens on this one, like a via; a line here can start from it.
type linkIn struct {
	ID             int    `json:"id"`
	SourceTicketID int    `json:"sourceTicketId"`
	SourceTicket   string `json:"sourceTicket"`
	Label          string `json:"label"`
	Channel        string `json:"channel"`
	Contact        string `json:"contact"`
	Outcome        string `json:"outcome"`
	Note           string `json:"note"`
}

var channels = []string{"call", "whatsapp", "email", "meeting", "linkedin", "in_person", "referral", "other"}

func resolveTicket(ctx *context, ref string) (int, error) {
	if id, err := positiveID(ref); err == nil {
		return id, nil
	}
	var out struct{ Tickets []ticket }
	if err := ctx.call("GET", "/api/v1/brm", nil, &out); err != nil {
		return 0, err
	}
	var found []ticket
	for _, t := range out.Tickets {
		if strings.Contains(strings.ToLower(t.Name), strings.ToLower(ref)) {
			found = append(found, t)
		}
	}
	switch len(found) {
	case 0:
		return 0, &apiError{status: 404, code: "not_found", message: fmt.Sprintf("no ticket matches %q", ref)}
	case 1:
		return found[0].ID, nil
	}
	return 0, fmt.Errorf("%q matches several tickets; use the id from: rmgr brm", ref)
}

func cmdBrm(ctx *context, args []string) error {
	usage := commands["brm"].usage
	if len(args) == 0 || (len(args) == 1 && args[0] == "--json") {
		return listTickets(ctx)
	}
	verb, rest, err := subcommand(args, usage, "show", "new", "edit", "rm", "log", "conn", "handoff", "link", "unlink")
	if err != nil {
		return err
	}
	p, err := parseFlags(rest, []string{"name", "kind", "status", "summary", "via", "on", "at", "with", "as", "outcome", "remarks", "after", "from-link", "line", "merge", "type", "to", "note"}, []string{"yes", "no-merge"})
	if err != nil {
		return err
	}
	if verb == "new" {
		if len(p.args) != 1 {
			return errors.New(`usage: rmgr brm new "name" [--kind organization] [--status prospect] [--summary TEXT]`)
		}
		body := map[string]any{"name": p.args[0]}
		for _, f := range []string{"kind", "status", "summary"} {
			if v, ok := p.values[f]; ok {
				body[f] = v
			}
		}
		var out struct{ ID int }
		if err := ctx.call("POST", "/api/v1/brm", body, &out); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Created ticket %d, %s. Log its first connection with: rmgr brm log %d --via call --with NAME", out.ID, p.args[0], out.ID), map[string]any{"id": out.ID})
		return nil
	}
	if len(p.args) < 1 {
		return fmt.Errorf("usage: rmgr %s", usage)
	}
	id, err := resolveTicket(ctx, p.args[0])
	if err != nil {
		return err
	}
	path := fmt.Sprintf("/api/v1/brm/%d", id)
	switch verb {
	case "show":
		return showTicket(ctx, id)
	case "edit":
		body := map[string]any{}
		for _, f := range []string{"name", "kind", "status", "summary"} {
			if v, ok := p.values[f]; ok {
				body[f] = v
			}
		}
		if len(body) == 0 {
			return errors.New("nothing to change; give --name, --kind, --status or --summary")
		}
		if err := ctx.call("PATCH", path, body, nil); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Updated ticket %d.", id), nil)
	case "rm":
		if err := confirm(p, fmt.Sprintf("Delete ticket %d and its whole map? Leads, to-dos and projects made from it stay.", id)); err != nil {
			return err
		}
		if err := ctx.call("DELETE", path, nil, nil); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Deleted ticket %d.", id), nil)
	case "log":
		body, err := connectionBody(p, true)
		if err != nil {
			return err
		}
		// Past the first connection, every connection follows one. Without --after or --from-link, it follows the
		// newest on its --line, or the newest of all.
		if _, after := body["parentId"]; !after {
			if _, via := body["viaId"]; !via {
				var d struct{ Connections []connection }
				if err := ctx.call("GET", path, nil, &d); err != nil {
					return err
				}
				if len(d.Connections) > 0 {
					follow := d.Connections[0]
					for _, c := range d.Connections {
						if c.Lane == p.values["line"] {
							follow = c
							break
						}
					}
					body["parentId"] = follow.ID
				}
			}
		}
		var out struct{ ID int }
		if err := ctx.call("POST", path+"/connections", body, &out); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Logged connection %d.", out.ID), map[string]any{"id": out.ID})
	case "conn":
		if len(p.args) != 3 || (p.args[1] != "edit" && p.args[1] != "rm") {
			return errors.New("usage: rmgr brm conn T edit|rm CONNECTION [options]")
		}
		conn, err := positiveID(p.args[2])
		if err != nil {
			return err
		}
		cpath := fmt.Sprintf("%s/connections/%d", path, conn)
		if p.args[1] == "rm" {
			if err := confirm(p, fmt.Sprintf("Delete connection %d? The ones after it join the one before it.", conn)); err != nil {
				return err
			}
			if err := ctx.call("DELETE", cpath, nil, nil); err != nil {
				return err
			}
			report(ctx, fmt.Sprintf("Deleted connection %d.", conn), nil)
			return nil
		}
		body, err := connectionBody(p, false)
		if err != nil {
			return err
		}
		if len(body) == 0 {
			return errors.New("nothing to change; give --via, --on, --at, --with, --as, --outcome, --remarks, --line, --after, --from-link, --merge or --no-merge")
		}
		if err := ctx.call("PATCH", cpath, body, nil); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Updated connection %d.", conn), nil)
	case "link":
		if len(p.args) != 2 || p.values["to"] == "" {
			return errors.New(`usage: rmgr brm link T CONNECTION --to T2[,T3] [--note "why"]`)
		}
		conn, err := positiveID(p.args[1])
		if err != nil {
			return err
		}
		var to []int
		for _, ref := range strings.Split(p.values["to"], ",") {
			t, err := resolveTicket(ctx, strings.TrimSpace(ref))
			if err != nil {
				return err
			}
			to = append(to, t)
		}
		var out struct{ Linked int }
		if err := ctx.call("POST", fmt.Sprintf("%s/connections/%d/links", path, conn), map[string]any{"to": to, "note": p.values["note"]}, &out); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Linked connection %d to %d record(s). There, a line can start from it: rmgr brm log T2 --from-link LINK ...", conn, out.Linked), map[string]any{"linked": out.Linked})
	case "unlink":
		if len(p.args) != 2 {
			return errors.New("usage: rmgr brm unlink T LINK")
		}
		link, err := positiveID(p.args[1])
		if err != nil {
			return err
		}
		if err := confirm(p, fmt.Sprintf("Remove link %d? Lines that started from it stay, unattached.", link)); err != nil {
			return err
		}
		if err := ctx.call("DELETE", fmt.Sprintf("%s/links/%d", path, link), nil, nil); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Removed link %d.", link), nil)
	case "handoff":
		if len(p.args) != 3 {
			return errors.New(`usage: rmgr brm handoff T CONNECTION "project name" --type client|experimental`)
		}
		conn, err := positiveID(p.args[1])
		if err != nil {
			return err
		}
		kind := firstNonEmpty(p.values["type"], "client")
		if kind != "client" && kind != "experimental" {
			return errors.New("--type is client or experimental")
		}
		var out struct {
			ProjectID int `json:"projectId"`
		}
		if err := ctx.call("POST", fmt.Sprintf("%s/connections/%d/handoff", path, conn), map[string]any{"name": p.args[2], "type": kind}, &out); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Created %s project %d, %s, linked to connection %d.", typeName(kind), out.ProjectID, p.args[2], conn), map[string]any{"projectId": out.ProjectID})
	}
	return nil
}

// connectionBody reads the connection flags. Adding needs --via; the date defaults to today.
func connectionBody(p *parsed, adding bool) (map[string]any, error) {
	body := map[string]any{}
	if v, ok := p.values["via"]; ok {
		valid := false
		for _, c := range channels {
			valid = valid || c == v
		}
		if !valid {
			return nil, fmt.Errorf("--via is one of: %s", strings.Join(channels, ", "))
		}
		body["channel"] = v
	} else if adding {
		return nil, fmt.Errorf("say how with --via, one of: %s", strings.Join(channels, ", "))
	}
	for flag, field := range map[string]string{"on": "on", "at": "time", "with": "contact", "as": "contactType", "outcome": "outcome", "remarks": "remarks", "line": "lane"} {
		if v, ok := p.values[flag]; ok {
			body[field] = v
		}
	}
	if p.values["after"] != "" && p.values["from-link"] != "" {
		return nil, errors.New("give --after or --from-link, not both")
	}
	for flag, field := range map[string]string{"after": "parentId", "from-link": "viaId", "merge": "mergeId"} {
		if v, ok := p.values[flag]; ok {
			id, err := positiveID(v)
			if err != nil {
				return nil, err
			}
			body[field] = id
		}
	}
	if p.bools["no-merge"] {
		body["mergeId"] = ""
	}
	if adding {
		if _, ok := body["on"]; !ok {
			body["on"] = today()
		}
	}
	return body, nil
}

func listTickets(ctx *context) error {
	var out struct{ Tickets []ticket }
	if done, err := ctx.get("/api/v1/brm", &out); done || err != nil {
		return err
	}
	if len(out.Tickets) == 0 {
		fmt.Println(`No tickets yet. Create one with: rmgr brm new "name"`)
		return nil
	}
	t := newTable("ID", "TICKET", "KIND", "STATUS", "CONNECTIONS", "LAST", "LEADS", "PROJECTS")
	for _, x := range out.Tickets {
		t.row(x.ID, x.Name, x.Kind, x.Status, fmt.Sprintf("%d on %d lines", x.Connections, x.Lanes), orDash(x.Last), x.Leads, x.Projects)
	}
	t.print()
	return nil
}

// showTicket prints the map like "git log --graph": one column per line, newest first.
func showTicket(ctx *context, id int) error {
	var d struct {
		Ticket      ticket
		Lines       []string
		LinksIn     []linkIn `json:"linksIn"`
		Connections []connection
	}
	if done, err := ctx.get(fmt.Sprintf("/api/v1/brm/%d", id), &d); done || err != nil {
		return err
	}
	fmt.Printf("%s  (ticket %d, %s, %s)\n", clean(d.Ticket.Name), d.Ticket.ID, d.Ticket.Kind, d.Ticket.Status)
	if d.Ticket.Summary != "" {
		fmt.Println(clean(d.Ticket.Summary))
	}
	fmt.Println()
	if len(d.Connections) == 0 && len(d.LinksIn) == 0 {
		fmt.Printf("No connections yet. Log one with: rmgr brm log %d --via call --with NAME\n", id)
		return nil
	}
	if len(d.LinksIn) > 0 {
		fmt.Println("Links from other records (start a line with --from-link LINK):")
		for _, l := range d.LinksIn {
			what := l.Channel
			if l.Contact != "" {
				what += " with " + l.Contact
			}
			text := fmt.Sprintf("  link %d  from %s (ticket %d), %s  %s", l.ID, l.SourceTicket, l.SourceTicketID, l.Label, what)
			if l.Outcome != "" {
				text += ": " + l.Outcome
			}
			if l.Note != "" {
				text += "  [" + l.Note + "]"
			}
			fmt.Println(oneLine(text))
		}
		fmt.Println()
	}
	if len(d.Connections) > 0 {
		fmt.Println(graph(d.Lines, d.Connections))
	}
	return nil
}

// graph draws one row per connection. A line is drawn from its newest connection down to where it
// started (its parent on another line), and up to any connection that merges it.
func graph(lines []string, conns []connection) string {
	row := map[int]int{}
	for i, c := range conns {
		row[c.ID] = i
	}
	col := map[string]int{}
	for i, l := range lines {
		col[l] = i
	}
	top := make([]int, len(lines))
	bottom := make([]int, len(lines))
	for i := range lines {
		top[i], bottom[i] = len(conns), -1
	}
	// A line runs from its newest connection down to its oldest, and on to where it forked off another line.
	first := map[string]int{}
	for i, c := range conns {
		first[c.Lane] = i
	}
	for i, c := range conns {
		l := col[c.Lane]
		top[l], bottom[l] = min(top[l], i), max(bottom[l], i)
		if r, ok := row[c.ParentID]; ok && c.ParentID > 0 && first[c.Lane] == i {
			bottom[l] = max(bottom[l], r)
		}
		if r, ok := row[c.MergeID]; ok && c.MergeID > 0 {
			ml := col[conns[r].Lane]
			top[ml] = min(top[ml], i)
		}
	}
	var b strings.Builder
	b.WriteString("    " + strings.Repeat(" ", 2*len(lines)))
	for i, l := range lines {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%c %s", 'a'+i, l)
	}
	b.WriteString("\n")
	for i, c := range conns {
		cells := make([]string, len(lines))
		for l := range lines {
			cells[l] = " "
			if i > top[l] && i <= bottom[l] {
				cells[l] = "|"
			}
		}
		cells[col[c.Lane]] = "*"
		text := fmt.Sprintf("%3d %s %s", c.ID, strings.Join(cells, " "), c.Label)
		what := c.Channel
		if c.Contact != "" {
			what += " with " + c.Contact
		}
		text += "  " + what
		if c.Outcome != "" {
			text += ": " + c.Outcome
		}
		var tags []string
		if p, ok := row[c.ParentID]; ok && c.ParentID > 0 && conns[p].Lane != c.Lane && first[c.Lane] == i {
			tags = append(tags, fmt.Sprintf("branched from %d", c.ParentID))
		}
		if c.ViaID > 0 {
			tags = append(tags, fmt.Sprintf("from link %d", c.ViaID))
		}
		for _, l := range c.LinksOut {
			tags = append(tags, fmt.Sprintf("linked to %s (link %d)", l.Ticket, l.ID))
		}
		if c.MergeID > 0 {
			tags = append(tags, fmt.Sprintf("merges %d", c.MergeID))
		}
		if c.Project != "" {
			tags = append(tags, fmt.Sprintf("project %d %s %d%%", c.ProjectID, c.Project, c.ProjectDone))
		}
		for _, l := range c.Leads {
			tags = append(tags, fmt.Sprintf("lead %d %s (%s)", l.ID, l.Name, l.Status))
		}
		if n := len(c.Todos); n > 0 {
			tags = append(tags, fmt.Sprintf("%d to-do%s", n, map[bool]string{true: "s"}[n > 1]))
		}
		if len(tags) > 0 {
			text += "  [" + strings.Join(tags, "; ") + "]"
		}
		b.WriteString(oneLine(text) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}
