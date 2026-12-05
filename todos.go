package main

import (
	"errors"
	"fmt"
)

type todo struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Notes    string `json:"notes"`
	Due      string `json:"due"`
	Time     string `json:"time"`
	Done     bool   `json:"done"`
	Author   string `json:"author"`
	Assignee string `json:"assignee"`
}

func cmdTodos(ctx *context, args []string) error {
	p, err := parseFlags(args, nil, []string{"org"})
	if err != nil {
		return err
	}
	if err := p.need(0, commands["todos"].usage); err != nil {
		return err
	}
	var out struct{ Todos []todo }
	if done, err := ctx.get("/api/v1/todos"+scopeQuery(p), &out); done || err != nil {
		return err
	}
	if len(out.Todos) == 0 {
		fmt.Println("No to-dos.")
		return nil
	}
	headers := []string{"ID", "", "DUE", "TIME", "TO-DO", "NOTES"}
	if p.bools["org"] {
		headers = append(headers, "FOR", "BY")
	}
	t := newTable(headers...)
	for _, td := range out.Todos {
		mark := "[ ]"
		if td.Done {
			mark = "[x]"
		}
		cells := []any{td.ID, mark, orDash(td.Due), orDash(td.Time), td.Title, td.Notes}
		if p.bools["org"] {
			cells = append(cells, orDash(td.Assignee), td.Author)
		}
		t.row(cells...)
	}
	t.print()
	return nil
}

// assigneeID finds the one person an organization to-do is for; "me" is the signed-in person.
func assigneeID(ctx *context, ref string) (int, error) {
	if ref == "me" || ref == "myself" {
		var me struct{ User user }
		if err := ctx.call("GET", "/api/v1/me", nil, &me); err != nil {
			return 0, err
		}
		return me.User.ID, nil
	}
	var out struct{ People []person }
	if err := ctx.call("GET", "/api/v1/people?audience=1", nil, &out); err != nil {
		return 0, err
	}
	who, err := resolvePerson(out.People, ref, "active")
	return who.ID, err
}

func cmdTodo(ctx *context, args []string) error {
	usage := commands["todo"].usage
	verb, rest, err := subcommand(args, usage, "add", "edit", "done", "undo", "rm")
	if err != nil {
		return err
	}
	p, err := parseFlags(rest, []string{"title", "notes", "due", "at", "for", "brm"}, []string{"org", "yes", "no-date"})
	if err != nil {
		return err
	}
	if len(p.args) != 1 {
		return fmt.Errorf("usage: rmgr %s", usage)
	}
	if p.values["for"] != "" && !p.bools["org"] {
		return errors.New("--for is for organization to-dos; add --org")
	}
	scope := "private"
	if p.bools["org"] {
		scope = "org"
	}
	body := map[string]any{}
	for flag, field := range map[string]string{"notes": "notes", "due": "due", "at": "time"} {
		if v, ok := p.values[flag]; ok {
			body[field] = v
		}
	}
	if v, ok := p.values["brm"]; ok {
		if verb != "add" {
			return errors.New("--brm is for adding a to-do from a BRM connection")
		}
		id, err := positiveID(v)
		if err != nil {
			return err
		}
		body["brmNode"] = id
	}
	if v, ok := p.values["for"]; ok {
		id, err := assigneeID(ctx, v)
		if err != nil {
			return err
		}
		body["assignee"] = id
	}
	if verb == "add" {
		if scope == "org" && body["assignee"] == nil {
			return errors.New("an organization to-do is for one person: add --for USER")
		}
		body["title"], body["scope"] = p.args[0], scope
		var out struct{ ID int }
		if err := ctx.call("POST", "/api/v1/todos", body, &out); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Added to-do %d.", out.ID), map[string]any{"id": out.ID})
		return nil
	}
	id, err := positiveID(p.args[0])
	if err != nil {
		return err
	}
	path := fmt.Sprintf("/api/v1/todos/%d%s", id, scopeQuery(p))
	switch verb {
	case "edit":
		if v, ok := p.values["title"]; ok {
			body["title"] = v
		}
		if p.bools["no-date"] {
			body["due"], body["time"] = "", ""
		}
		if len(body) == 0 {
			return errors.New("nothing to change; give --title, --notes, --due, --at, --no-date or --for")
		}
		err = ctx.call("PATCH", path, body, nil)
	case "done", "undo":
		err = ctx.call("PATCH", path, map[string]bool{"done": verb == "done"}, nil)
	case "rm":
		if err := confirm(p, fmt.Sprintf("Delete to-do %d?", id)); err != nil {
			return err
		}
		err = ctx.call("DELETE", path, nil, nil)
	}
	if err == nil {
		report(ctx, map[string]string{"edit": "Updated.", "done": "Ticked.", "undo": "Unticked.", "rm": "Deleted."}[verb], nil)
	}
	return err
}
