package main

import (
	"errors"
	"fmt"
	"strings"
)

// Sub-points, for projects ("rmgr sub") and leads ("rmgr lead sub"). SUB is the id shown as s12 in the points list.
func subID(ref string) (int, error) { return positiveID(strings.TrimPrefix(ref, "s")) }

// subCommand runs a sub-point verb. base is the project's or lead's API path; people finds the USER for --for.
func subCommand(ctx *context, base, list string, verb string, p *parsed, people func() ([]person, error)) error {
	forBody := func(body map[string]any) error {
		v, ok := p.values["for"]
		if !ok {
			return nil
		}
		if v == "anyone" || v == "" {
			body["for"] = nil
			return nil
		}
		list, err := people()
		if err != nil {
			return err
		}
		who, err := resolvePerson(list, v, "here")
		if err != nil {
			return err
		}
		body["for"] = who.ID
		return nil
	}
	if verb == "add" {
		if len(p.args) != 3 {
			return errors.New(`give the point and the sub-point's title, for example: POINT "Write the copy"`)
		}
		pt, _, err := resolvePoint(ctx, base, list, p.args[1])
		if err != nil {
			return err
		}
		body := map[string]any{"title": p.args[2]}
		if err := forBody(body); err != nil {
			return err
		}
		if err := ctx.call("POST", fmt.Sprintf("%s/points/%d/subpoints", base, pt.id), body, nil); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Added %q under %q.", p.args[2], pt.title), nil)
		return nil
	}
	if len(p.args) != 2 {
		return errors.New("give the sub-point's id, shown as s12 in the points list")
	}
	id, err := subID(p.args[1])
	if err != nil {
		return err
	}
	path := fmt.Sprintf("%s/subpoints/%d", base, id)
	switch verb {
	case "done", "undo":
		err = ctx.call("PATCH", path, map[string]any{"done": verb == "done"}, nil)
		if err == nil {
			report(ctx, map[string]string{"done": "Ticked", "undo": "Unticked"}[verb]+fmt.Sprintf(" sub-point s%d.", id), nil)
		}
	case "edit":
		body := map[string]any{}
		if v, ok := p.values["title"]; ok {
			body["title"] = v
		}
		if err := forBody(body); err != nil {
			return err
		}
		if len(body) == 0 {
			return errors.New("nothing to change; give --title or --for USER|anyone")
		}
		err = ctx.call("PATCH", path, body, nil)
		if err == nil {
			report(ctx, fmt.Sprintf("Updated sub-point s%d.", id), nil)
		}
	case "rm":
		if err := confirm(p, fmt.Sprintf("Remove sub-point s%d?", id)); err != nil {
			return err
		}
		err = ctx.call("DELETE", path, nil, nil)
		if err == nil {
			report(ctx, fmt.Sprintf("Removed sub-point s%d.", id), nil)
		}
	}
	return err
}

func cmdSub(ctx *context, args []string) error {
	usage := commands["sub"].usage
	verb, rest, err := subcommand(args, usage, "add", "edit", "done", "undo", "rm")
	if err != nil {
		return err
	}
	p, err := parseFlags(rest, []string{"for", "title"}, []string{"yes"})
	if err != nil {
		return err
	}
	if len(p.args) < 2 {
		return fmt.Errorf("usage: rmgr %s", usage)
	}
	projectID, err := resolveProject(ctx, p.args[0])
	if err != nil {
		return err
	}
	return subCommand(ctx, fmt.Sprintf("/api/v1/projects/%d", projectID), fmt.Sprintf("points %d", projectID), verb, p, func() ([]person, error) {
		return projectMembers(ctx, projectID)
	})
}

// Sales.

type lead struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Company     string `json:"company"`
	Role        string `json:"role"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	Source      string `json:"source"`
	Requirement string `json:"requirement"`
	Notes       string `json:"notes"`
	PostedLabel string `json:"postedLabel"`
	Status      string `json:"status"`
	NextStep    string `json:"nextStep"`
	NextLabel   string `json:"nextLabel"`
	OwnerID     int    `json:"ownerId"`
	Owner       string `json:"owner"`
	Author      string `json:"author"`
	ProjectID   int    `json:"projectId"`
	Project     string `json:"project"`
	Done        int    `json:"done"`
	FollowUp    *struct {
		Due  string `json:"due"`
		Text string `json:"text"`
	} `json:"followUp"`
	Brm *struct {
		TicketID     int    `json:"ticketId"`
		Ticket       string `json:"ticket"`
		ConnectionID int    `json:"connectionId"`
	} `json:"brm"`
}

var leadStatuses = map[string]string{"new": "New", "contacted": "Contacted", "discovery": "Discovery", "proposal": "Proposal sent", "won": "Won", "lost": "Lost", "parked": "Parked"}

func listLeads(ctx *context) ([]lead, error) {
	var out struct{ Leads []lead }
	err := ctx.call("GET", "/api/v1/leads", nil, &out)
	return out.Leads, err
}

// resolveLead accepts a lead's id or a unique part of its name or company.
func resolveLead(ctx *context, ref string) (int, error) {
	if id, err := positiveID(ref); err == nil {
		return id, nil
	}
	leads, err := listLeads(ctx)
	if err != nil {
		return 0, err
	}
	var found []lead
	for _, l := range leads {
		if strings.Contains(strings.ToLower(l.Name+" "+l.Company), strings.ToLower(ref)) {
			found = append(found, l)
		}
	}
	switch len(found) {
	case 0:
		return 0, &apiError{status: 404, code: "not_found", message: fmt.Sprintf("no lead matches %q", ref)}
	case 1:
		return found[0].ID, nil
	}
	return 0, fmt.Errorf("%q matches several leads; use the id from: rmgr leads --all", ref)
}

// salesTeam is who a lead, or a lead's sub-point, can be given to.
func salesTeam(ctx *context) ([]person, error) {
	var out struct{ Team []person }
	err := ctx.call("GET", "/api/v1/leads", nil, &out)
	return out.Team, err
}

func cmdLeads(ctx *context, args []string) error {
	p, err := parseFlags(args, []string{"status"}, []string{"all"})
	if err != nil {
		return err
	}
	if err := p.need(0, commands["leads"].usage); err != nil {
		return err
	}
	if s := p.values["status"]; s != "" && leadStatuses[s] == "" {
		return errors.New("--status is new, contacted, discovery, proposal, won, lost or parked")
	}
	leads, err := listLeads(ctx)
	if err != nil {
		return err
	}
	kept := leads[:0]
	for _, l := range leads {
		open := l.Status != "won" && l.Status != "lost" && l.Status != "parked"
		if (p.values["status"] != "" && l.Status == p.values["status"]) || (p.values["status"] == "" && (p.bools["all"] || open)) {
			kept = append(kept, l)
		}
	}
	if ctx.json {
		printJSON(map[string]any{"leads": kept})
		return nil
	}
	if len(kept) == 0 {
		fmt.Println("No leads here. rmgr leads --all shows every lead.")
		return nil
	}
	t := newTable("ID", "LEAD", "COMPANY", "STATUS", "OWNER", "NEXT STEP", "BY", "PROGRESS")
	for _, l := range kept {
		t.row(l.ID, l.Name, orDash(l.Company), leadStatuses[l.Status], l.Owner, orDash(l.NextStep), orDash(l.NextLabel), fmt.Sprintf("%d%%", l.Done))
	}
	t.print()
	return nil
}

var leadFlags = map[string]string{"company": "company", "role": "role", "email": "email", "phone": "phone", "source": "source", "req": "requirement", "notes": "notes", "posted": "posted", "next": "nextStep", "next-date": "nextDate"}

func leadFlagNames() []string {
	names := []string{"owner", "from-brm", "status", "on", "via", "share", "due", "name", "to", "for", "title"}
	for f := range leadFlags {
		names = append(names, f)
	}
	return names
}

func cmdLead(ctx *context, args []string) error {
	usage := commands["lead"].usage
	if len(args) == 1 && !strings.HasPrefix(args[0], "-") {
		return showLead(ctx, args[0])
	}
	verb, rest, err := subcommand(args, usage, "new", "edit", "status", "assign", "log", "unlog", "point", "sub", "rm")
	if err != nil {
		return err
	}
	if verb == "point" || verb == "sub" {
		return leadPoints(ctx, verb, rest)
	}
	p, err := parseFlags(rest, leadFlagNames(), []string{"yes"})
	if err != nil {
		return err
	}
	if verb == "new" {
		if len(p.args) != 1 {
			return errors.New(`usage: rmgr lead new "name" [--company ...]`)
		}
		body := map[string]any{"name": p.args[0]}
		for flag, field := range leadFlags {
			if v, ok := p.values[flag]; ok {
				body[field] = v
			}
		}
		if v := p.values["owner"]; v != "" {
			team, err := salesTeam(ctx)
			if err != nil {
				return err
			}
			who, err := resolvePerson(team, v, "on the Sales team")
			if err != nil {
				return err
			}
			body["owner"] = who.ID
		}
		if v := p.values["from-brm"]; v != "" {
			id, err := positiveID(v)
			if err != nil {
				return err
			}
			body["brmNode"] = id
		}
		var out struct{ ID int }
		if err := ctx.call("POST", "/api/v1/leads", body, &out); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Created lead %d, %s. It starts with the points Inquiry, Discovery, Proposal and Approval.", out.ID, p.args[0]), map[string]any{"id": out.ID})
		return nil
	}
	if len(p.args) < 1 {
		return fmt.Errorf("usage: rmgr %s", usage)
	}
	id, err := resolveLead(ctx, p.args[0])
	if err != nil {
		return err
	}
	path := fmt.Sprintf("/api/v1/leads/%d", id)
	switch verb {
	case "edit":
		body := map[string]any{}
		for flag, field := range leadFlags {
			if v, ok := p.values[flag]; ok {
				body[field] = v
			}
		}
		if v, ok := p.values["name"]; ok {
			body["name"] = v
		}
		if len(body) == 0 {
			return errors.New("nothing to change; give --name, --company, --role, --email, --phone, --source, --req, --notes, --posted, --next or --next-date")
		}
		if err := ctx.call("PATCH", path, body, nil); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Updated lead %d.", id), nil)
	case "status":
		if len(p.args) != 2 || leadStatuses[p.args[1]] == "" {
			return errors.New("usage: rmgr lead status L new|contacted|discovery|proposal|won|lost|parked")
		}
		if p.args[1] == "won" {
			if err := confirm(p, "Mark the lead as won? This ticks its points and creates its Client project, with the owner as project manager."); err != nil {
				return err
			}
		}
		var out struct {
			ProjectID int `json:"projectId"`
		}
		if err := ctx.call("PATCH", path, map[string]any{"status": p.args[1]}, &out); err != nil {
			return err
		}
		msg := fmt.Sprintf("Lead %d is now %s.", id, leadStatuses[p.args[1]])
		if p.args[1] == "won" && out.ProjectID > 0 {
			msg += fmt.Sprintf(" Its client project is %d: rmgr project %d", out.ProjectID, out.ProjectID)
		}
		report(ctx, msg, map[string]any{"projectId": out.ProjectID})
	case "assign":
		if len(p.args) != 2 {
			return errors.New("usage: rmgr lead assign L USER")
		}
		team, err := salesTeam(ctx)
		if err != nil {
			return err
		}
		who, err := resolvePerson(team, p.args[1], "on the Sales team")
		if err != nil {
			return err
		}
		if err := ctx.call("PATCH", path, map[string]any{"owner": who.ID}, nil); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Lead %d now belongs to %s.", id, who.Name), nil)
	case "log":
		if len(p.args) != 2 {
			return errors.New(`usage: rmgr lead log L "what was sent or said" [--via email] [--on DATE]`)
		}
		body := map[string]any{"summary": p.args[1], "channel": firstNonEmpty(p.values["via"], "email"), "on": firstNonEmpty(p.values["on"], today())}
		var out struct{ ID int }
		if err := ctx.call("POST", path+"/contacts", body, &out); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Logged entry %d on lead %d.", out.ID, id), map[string]any{"id": out.ID})
	case "unlog":
		if len(p.args) != 2 {
			return errors.New("usage: rmgr lead unlog L ENTRY")
		}
		entry, err := positiveID(p.args[1])
		if err != nil {
			return err
		}
		if err := confirm(p, fmt.Sprintf("Remove contact entry %d?", entry)); err != nil {
			return err
		}
		if err := ctx.call("DELETE", fmt.Sprintf("%s/contacts/%d", path, entry), nil, nil); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Removed entry %d.", entry), nil)
	case "rm":
		if err := confirm(p, fmt.Sprintf("Delete lead %d with its points, contact log and history? A project it created stays.", id)); err != nil {
			return err
		}
		if err := ctx.call("DELETE", path, nil, nil); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Deleted lead %d.", id), nil)
	}
	return nil
}

// "rmgr lead point VERB L ..." and "rmgr lead sub VERB L ...", the same as for projects.
func leadPoints(ctx *context, kind string, args []string) error {
	usage := commands["lead"].usage
	verbs := []string{"done", "undo", "add", "edit", "rm", "move"}
	if kind == "sub" {
		verbs = []string{"add", "edit", "done", "undo", "rm"}
	}
	verb, rest, err := subcommand(args, usage, verbs...)
	if err != nil {
		return err
	}
	p, err := parseFlags(rest, []string{"share", "due", "name", "to", "for", "title"}, []string{"yes", "no-due"})
	if err != nil {
		return err
	}
	if len(p.args) < 2 {
		return fmt.Errorf("usage: rmgr %s", usage)
	}
	id, err := resolveLead(ctx, p.args[0])
	if err != nil {
		return err
	}
	base, list := fmt.Sprintf("/api/v1/leads/%d", id), fmt.Sprintf("lead %d", id)
	if kind == "point" {
		if len(p.args) != 2 {
			return fmt.Errorf("usage: rmgr %s", usage)
		}
		return pointCommand(ctx, base, list, verb, p)
	}
	return subCommand(ctx, base, list, verb, p, func() ([]person, error) { return salesTeam(ctx) })
}

func showLead(ctx *context, ref string) error {
	id, err := resolveLead(ctx, ref)
	if err != nil {
		return err
	}
	var d struct {
		Lead     lead
		Points   []pointRow
		Contacts []struct {
			ID      int    `json:"id"`
			OnLabel string `json:"onLabel"`
			Channel string `json:"channel"`
			Summary string `json:"summary"`
			By      string `json:"by"`
		}
		History []struct {
			Actor  string `json:"actor"`
			Detail string `json:"detail"`
			At     string `json:"at"`
		}
		FollowUp *struct {
			Due  string `json:"due"`
			Text string `json:"text"`
		} `json:"followUp"`
	}
	if done, err := ctx.get(fmt.Sprintf("/api/v1/leads/%d", id), &d); done || err != nil {
		return err
	}
	l := d.Lead
	fmt.Printf("%s  (lead %d)\n", clean(l.Name), l.ID)
	for _, kv := range [][2]string{{"Company", l.Company}, {"Role", l.Role}, {"Email", l.Email}, {"Phone", l.Phone}, {"Source", l.Source}, {"Posted", l.PostedLabel}, {"Status", leadStatuses[l.Status]}, {"Owner", l.Owner}} {
		if kv[1] != "" {
			fmt.Printf("%-12s %s\n", kv[0]+":", oneLine(kv[1]))
		}
	}
	if l.Requirement != "" {
		fmt.Printf("Requirement: %s\n", clean(l.Requirement))
	}
	if l.Notes != "" {
		fmt.Printf("Notes:       %s\n", clean(l.Notes))
	}
	next := orDash(l.NextStep)
	if l.NextLabel != "" {
		next += " by " + l.NextLabel
	}
	fmt.Printf("Next step:   %s\n", oneLine(next))
	if d.FollowUp != nil {
		if d.FollowUp.Due != "" {
			fmt.Printf("Follow-up:   %s due %s\n", d.FollowUp.Text, d.FollowUp.Due)
		} else {
			fmt.Printf("Follow-up:   %s\n", d.FollowUp.Text)
		}
	}
	if l.ProjectID > 0 {
		fmt.Printf("Project:     %s (rmgr project %d)\n", oneLine(l.Project), l.ProjectID)
	}
	if l.Brm != nil {
		fmt.Printf("From BRM:    %s, connection %d\n", oneLine(l.Brm.Ticket), l.Brm.ConnectionID)
	}
	fmt.Printf("Progress:    %s\n\n", bar(l.Done))
	printPointRows(d.Points)
	fmt.Println()
	if len(d.Contacts) == 0 {
		fmt.Println("Contact log: nothing yet.")
	} else {
		t := newTable("ENTRY", "DATE", "VIA", "WHAT", "BY")
		for _, c := range d.Contacts {
			t.row(c.ID, c.OnLabel, c.Channel, c.Summary, orDash(c.By))
		}
		t.print()
	}
	return nil
}
