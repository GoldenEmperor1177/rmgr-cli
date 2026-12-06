package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// subcommand splits "point add ..." into "add" and the rest.
func subcommand(args []string, usage string, verbs ...string) (string, []string, error) {
	if len(args) > 0 {
		for _, v := range verbs {
			if args[0] == v {
				return v, args[1:], nil
			}
		}
	}
	return "", nil, fmt.Errorf("usage: rmgr %s", usage)
}

type pointRef struct {
	id, position int
	title        string
}

// resolvePoint accepts a point's number in the list (the # column) or a unique part of its title.
// base is the project's or the lead's API path; list is the command that shows the numbers.
func resolvePoint(ctx *context, base, list, ref string) (pointRef, int, error) {
	var d struct{ Points []pointRow }
	if err := ctx.call("GET", base, nil, &d); err != nil {
		return pointRef{}, 0, err
	}
	if n, err := strconv.Atoi(ref); err == nil {
		if n < 1 || n > len(d.Points) {
			return pointRef{}, 0, &apiError{status: 404, code: "not_found", message: fmt.Sprintf("there is no point %d; there are %d", n, len(d.Points))}
		}
		pt := d.Points[n-1]
		return pointRef{pt.ID, pt.Position, pt.Title}, len(d.Points), nil
	}
	var found []pointRef
	for _, pt := range d.Points {
		if strings.Contains(strings.ToLower(pt.Title), strings.ToLower(ref)) {
			found = append(found, pointRef{pt.ID, pt.Position, pt.Title})
		}
	}
	switch len(found) {
	case 0:
		return pointRef{}, 0, &apiError{status: 404, code: "not_found", message: fmt.Sprintf("no point matches %q", ref)}
	case 1:
		return found[0], len(d.Points), nil
	}
	return pointRef{}, 0, fmt.Errorf("%q matches several points; use its number from: rmgr %s", ref, list)
}

type person struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// resolvePerson finds one person in a list by id, email or a unique part of the name.
func resolvePerson(list []person, ref, where string) (person, error) {
	id, isID := strconv.Atoi(ref)
	var found []person
	for _, p := range list {
		if (isID == nil && p.ID == id) || strings.EqualFold(p.Email, ref) {
			return p, nil
		}
		if strings.Contains(strings.ToLower(p.Name), strings.ToLower(ref)) {
			found = append(found, p)
		}
	}
	switch len(found) {
	case 0:
		return person{}, &apiError{status: 404, code: "not_found", message: fmt.Sprintf("nobody %s matches %q", where, ref)}
	case 1:
		return found[0], nil
	}
	names := make([]string, len(found))
	for i, p := range found {
		names[i] = fmt.Sprintf("%d %s <%s>", p.ID, p.Name, p.Email)
	}
	return person{}, fmt.Errorf("%q matches several people; use the id or email:\n  %s", ref, strings.Join(names, "\n  "))
}

func projectMembers(ctx *context, projectID int) ([]person, error) {
	var d projectDetail
	if err := ctx.call("GET", fmt.Sprintf("/api/v1/projects/%d", projectID), nil, &d); err != nil {
		return nil, err
	}
	// Emails come from the people list, which only project managers and the platform admin may read.
	emails := map[int]string{}
	var people struct{ People []person }
	if ctx.call("GET", "/api/v1/people", nil, &people) == nil {
		for _, p := range people.People {
			emails[p.ID] = p.Email
		}
	}
	list := make([]person, len(d.Members))
	for i, m := range d.Members {
		list[i] = person{ID: m.ID, Name: m.Name, Email: emails[m.ID]}
	}
	return list, nil
}

func cmdPoint(ctx *context, args []string) error {
	usage := commands["point"].usage
	verb, rest, err := subcommand(args, usage, "done", "undo", "add", "edit", "rm", "move")
	if err != nil {
		return err
	}
	p, err := parseFlags(rest, []string{"share", "due", "name", "to"}, []string{"yes", "no-due"})
	if err != nil {
		return err
	}
	if len(p.args) != 2 {
		return fmt.Errorf("usage: rmgr %s", usage)
	}
	projectID, err := resolveProject(ctx, p.args[0])
	if err != nil {
		return err
	}
	return pointCommand(ctx, fmt.Sprintf("/api/v1/projects/%d", projectID), fmt.Sprintf("points %d", projectID), verb, p)
}

// pointCommand runs a point verb on a project's or a lead's points; p.args is [owner, POINT or "name"].
func pointCommand(ctx *context, base, list, verb string, p *parsed) error {
	if verb == "add" {
		share, err := strconv.ParseFloat(strings.TrimSuffix(p.values["share"], "%"), 64)
		if err != nil {
			return errors.New("give the point's share, for example --share 25")
		}
		body := map[string]any{"title": p.args[1], "percent": share, "due": p.values["due"]}
		if err := ctx.call("POST", base+"/points", body, nil); err != nil {
			return err
		}
		// A new point is sized against the work already there, then everything rescales to 100%.
		var d struct{ Points []pointRow }
		if err := ctx.call("GET", base, nil, &d); err == nil && len(d.Points) > 0 {
			last := d.Points[len(d.Points)-1]
			report(ctx, fmt.Sprintf("Added %q, sized at %g%% of the existing work. Its share is now %.1f%%.", last.Title, share, last.Percent), map[string]any{"id": last.ID, "share": last.Percent})
			return nil
		}
		report(ctx, fmt.Sprintf("Added %q.", p.args[1]), nil)
		return nil
	}
	pt, count, err := resolvePoint(ctx, base, list, p.args[1])
	if err != nil {
		return err
	}
	path := fmt.Sprintf("%s/points/%d", base, pt.id)
	switch verb {
	case "done", "undo":
		err = ctx.call("PATCH", path, map[string]any{"done": verb == "done"}, nil)
		if err == nil {
			report(ctx, fmt.Sprintf("%s %q.", map[string]string{"done": "Ticked", "undo": "Unticked"}[verb], pt.title), nil)
		}
	case "edit":
		body := map[string]any{}
		if v, ok := p.values["name"]; ok {
			body["title"] = v
		}
		if v, ok := p.values["share"]; ok {
			share, perr := strconv.ParseFloat(strings.TrimSuffix(v, "%"), 64)
			if perr != nil {
				return errors.New("--share takes a number, for example 25")
			}
			body["percent"] = share
		}
		if v, ok := p.values["due"]; ok {
			body["due"] = v
		}
		if p.bools["no-due"] {
			body["due"] = ""
		}
		if len(body) == 0 {
			return errors.New("nothing to change; give --name, --share, --due or --no-due")
		}
		err = ctx.call("PATCH", path, body, nil)
		if err == nil {
			report(ctx, fmt.Sprintf("Updated %q.", pt.title), nil)
		}
	case "move":
		to, perr := strconv.Atoi(p.values["to"])
		if perr != nil || to < 1 || to > count {
			return fmt.Errorf("give the new position with --to, from 1 to %d", count)
		}
		err = ctx.call("PATCH", path, map[string]any{"position": to}, nil)
		if err == nil {
			report(ctx, fmt.Sprintf("Moved %q to position %d.", pt.title, to), nil)
		}
	case "rm":
		if err := confirm(p, fmt.Sprintf("Remove point %q? The other points are rescaled.", pt.title)); err != nil {
			return err
		}
		err = ctx.call("DELETE", path, nil, nil)
		if err == nil {
			report(ctx, fmt.Sprintf("Removed %q.", pt.title), nil)
		}
	}
	return err
}

// Board items: tasks for every member; notices and goals for project managers.
func boardAdd(ctx *context, kind string, args []string) error {
	p, err := parseFlags(args, []string{"due"}, nil)
	if err != nil {
		return err
	}
	if len(p.args) != 2 {
		return fmt.Errorf("usage: rmgr %s add P \"text\"%s", kind, map[bool]string{true: "", false: " [--due DATE]"}[kind == "notice"])
	}
	if kind == "notice" && p.values["due"] != "" {
		return errors.New("notices have no date")
	}
	projectID, err := resolveProject(ctx, p.args[0])
	if err != nil {
		return err
	}
	var out struct{ ID int }
	if err := ctx.call("POST", fmt.Sprintf("/api/v1/projects/%d/board", projectID), map[string]any{"kind": kind, "body": p.args[1], "due": p.values["due"]}, &out); err != nil {
		return err
	}
	report(ctx, fmt.Sprintf("Added %s %d.", kind, out.ID), map[string]any{"id": out.ID})
	return nil
}

func boardItem(ctx *context, verb string, args []string) error {
	p, err := parseFlags(args, nil, []string{"yes"})
	if err != nil {
		return err
	}
	if len(p.args) != 2 {
		return fmt.Errorf("usage: rmgr ... %s P ID", verb)
	}
	projectID, err := resolveProject(ctx, p.args[0])
	if err != nil {
		return err
	}
	id, err := positiveID(p.args[1])
	if err != nil {
		return err
	}
	path := fmt.Sprintf("/api/v1/projects/%d/board/%d", projectID, id)
	if verb == "rm" {
		if err := confirm(p, fmt.Sprintf("Remove board item %d?", id)); err != nil {
			return err
		}
		if err := ctx.call("DELETE", path, nil, nil); err != nil {
			return err
		}
		report(ctx, "Removed.", nil)
		return nil
	}
	if err := ctx.call("PATCH", path, map[string]any{"done": verb == "done"}, nil); err != nil {
		return err
	}
	report(ctx, map[string]string{"done": "Ticked.", "undo": "Unticked."}[verb], nil)
	return nil
}

func cmdTask(ctx *context, args []string) error {
	verb, rest, err := subcommand(args, commands["task"].usage, "add", "done", "undo", "rm")
	if err != nil {
		return err
	}
	if verb == "add" {
		return boardAdd(ctx, "task", rest)
	}
	return boardItem(ctx, verb, rest)
}

func cmdGoal(ctx *context, args []string) error {
	verb, rest, err := subcommand(args, commands["goal"].usage, "add", "done", "undo")
	if err != nil {
		return err
	}
	if verb == "add" {
		return boardAdd(ctx, "goal", rest)
	}
	return boardItem(ctx, verb, rest)
}

func cmdNotice(ctx *context, args []string) error {
	_, rest, err := subcommand(args, commands["notice"].usage, "add")
	if err != nil {
		return err
	}
	return boardAdd(ctx, "notice", rest)
}

func cmdSay(ctx *context, args []string) error {
	if len(args) != 2 || strings.TrimSpace(args[1]) == "" {
		return fmt.Errorf("usage: rmgr %s", commands["say"].usage)
	}
	projectID, err := resolveProject(ctx, args[0])
	if err != nil {
		return err
	}
	var out struct{ ID int }
	if err := ctx.call("POST", fmt.Sprintf("/api/v1/projects/%d/chat", projectID), map[string]string{"body": args[1]}, &out); err != nil {
		return err
	}
	report(ctx, "Sent.", map[string]any{"id": out.ID})
	return nil
}

func cmdMember(ctx *context, args []string) error {
	usage := commands["member"].usage
	verb, rest, err := subcommand(args, usage, "add", "rm")
	if err != nil {
		return err
	}
	if len(rest) != 2 {
		return fmt.Errorf("usage: rmgr %s", usage)
	}
	projectID, err := resolveProject(ctx, rest[0])
	if err != nil {
		return err
	}
	var who person
	if verb == "add" {
		var out struct{ People []person }
		if err := ctx.call("GET", "/api/v1/people", nil, &out); err != nil {
			return err
		}
		if who, err = resolvePerson(out.People, rest[1], "active"); err != nil {
			return err
		}
		if err := ctx.call("POST", fmt.Sprintf("/api/v1/projects/%d/members", projectID), map[string]int{"userId": who.ID}, nil); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Added %s.", who.Name), nil)
		return nil
	}
	members, err := projectMembers(ctx, projectID)
	if err != nil {
		return err
	}
	if who, err = resolvePerson(members, rest[1], "on this project"); err != nil {
		return err
	}
	if err := ctx.call("DELETE", fmt.Sprintf("/api/v1/projects/%d/members/%d", projectID, who.ID), nil, nil); err != nil {
		return err
	}
	report(ctx, fmt.Sprintf("Removed %s.", who.Name), nil)
	return nil
}

func cmdAdmin(ctx *context, args []string) error {
	usage := commands["manager"].usage
	verb, rest, err := subcommand(args, usage, "set", "unset")
	if err != nil {
		return err
	}
	p, err := parseFlags(rest, nil, []string{"yes"})
	if err != nil {
		return err
	}
	if len(p.args) != 2 {
		return fmt.Errorf("usage: rmgr %s", usage)
	}
	projectID, err := resolveProject(ctx, p.args[0])
	if err != nil {
		return err
	}
	members, err := projectMembers(ctx, projectID)
	if err != nil {
		return err
	}
	who, err := resolvePerson(members, p.args[1], "on this project")
	if err != nil {
		return err
	}
	question := map[string]string{
		"set":   fmt.Sprintf("Make %s the project manager? They manage everything on this project except deleting it, and replace any current manager.", who.Name),
		"unset": fmt.Sprintf("Remove %s as project manager?", who.Name),
	}[verb]
	if err := confirm(p, question); err != nil {
		return err
	}
	if err := ctx.call("PATCH", fmt.Sprintf("/api/v1/projects/%d/members/%d", projectID, who.ID), map[string]bool{"projectAdmin": verb == "set"}, nil); err != nil {
		return err
	}
	report(ctx, map[string]string{"set": who.Name + " is now the project manager.", "unset": who.Name + " is no longer the project manager."}[verb], nil)
	return nil
}

// projectAction handles "project new|rename|rm"; anything else shows a project.
func projectAction(ctx *context, verb string, args []string) error {
	p, err := parseFlags(args, []string{"type"}, []string{"yes"})
	if err != nil {
		return err
	}
	switch verb {
	case "new":
		if len(p.args) != 1 {
			return errors.New(`usage: rmgr project new "name" [--type client|experimental]`)
		}
		var out struct{ ID int }
		if err := ctx.call("POST", "/api/v1/projects", map[string]string{"name": p.args[0], "type": firstNonEmpty(p.values["type"], "client")}, &out); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Created project %d.", out.ID), map[string]any{"id": out.ID})
	case "readonly":
		if len(p.args) != 2 || (p.args[1] != "on" && p.args[1] != "off") {
			return errors.New("usage: rmgr project readonly P on|off")
		}
		id, err := resolveProject(ctx, p.args[0])
		if err != nil {
			return err
		}
		if err := ctx.call("PATCH", fmt.Sprintf("/api/v1/projects/%d", id), map[string]bool{"readOnly": p.args[1] == "on"}, nil); err != nil {
			return err
		}
		report(ctx, map[string]string{"on": "The project is now read-only.", "off": "The project can be changed again."}[p.args[1]], nil)
	case "type":
		if len(p.args) != 2 || (p.args[1] != "client" && p.args[1] != "experimental") {
			return errors.New("usage: rmgr project type P client|experimental")
		}
		id, err := resolveProject(ctx, p.args[0])
		if err != nil {
			return err
		}
		if err := ctx.call("PATCH", fmt.Sprintf("/api/v1/projects/%d", id), map[string]string{"type": p.args[1]}, nil); err != nil {
			return err
		}
		report(ctx, "Marked as "+typeName(p.args[1])+".", nil)
	case "status":
		stages := map[string]string{"auto": "back to automatic, following the points", "paused": "Paused", "parked": "Parked", "completed": "Completed"}
		if len(p.args) != 2 || stages[p.args[1]] == "" {
			return errors.New("usage: rmgr project status P auto|paused|parked|completed")
		}
		id, err := resolveProject(ctx, p.args[0])
		if err != nil {
			return err
		}
		if err := ctx.call("PATCH", fmt.Sprintf("/api/v1/projects/%d", id), map[string]string{"status": p.args[1]}, nil); err != nil {
			return err
		}
		if p.args[1] == "auto" {
			report(ctx, "Status set back to automatic, following the points.", nil)
		} else {
			report(ctx, "Marked "+stages[p.args[1]]+".", nil)
		}
	case "rename":
		if len(p.args) != 2 {
			return errors.New(`usage: rmgr project rename P "name"`)
		}
		id, err := resolveProject(ctx, p.args[0])
		if err != nil {
			return err
		}
		if err := ctx.call("PATCH", fmt.Sprintf("/api/v1/projects/%d", id), map[string]string{"name": p.args[1]}, nil); err != nil {
			return err
		}
		report(ctx, "Renamed.", nil)
	case "rm":
		if len(p.args) != 1 {
			return errors.New("usage: rmgr project rm P")
		}
		id, err := resolveProject(ctx, p.args[0])
		if err != nil {
			return err
		}
		var d projectDetail
		if err := ctx.call("GET", fmt.Sprintf("/api/v1/projects/%d", id), nil, &d); err != nil {
			return err
		}
		// Deleting a project removes its points, board, chat and history, so the name must be typed.
		if !p.bools["yes"] {
			answer, err := ask(fmt.Sprintf("This deletes %q with its points, board, chat and history. Type its name to confirm: ", d.Project.Name))
			if err != nil {
				return err
			}
			if answer != d.Project.Name {
				return errors.New("the name did not match; nothing was deleted")
			}
		}
		if err := ctx.call("DELETE", fmt.Sprintf("/api/v1/projects/%d", id), nil, nil); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Deleted %q.", d.Project.Name), nil)
	}
	return nil
}
