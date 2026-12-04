package main

import (
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

func scopeQuery(p *parsed) string {
	if p.bools["org"] {
		return "?scope=org"
	}
	return ""
}

// audience turns --to into what the server expects: "everyone", or ids such as "4,9".
func audience(ctx *context, to string) (string, error) {
	if to == "" || strings.EqualFold(to, "everyone") {
		return "everyone", nil
	}
	var out struct{ People []person }
	if err := ctx.call("GET", "/api/v1/people?audience=1", nil, &out); err != nil {
		return "", err
	}
	var ids []string
	for _, ref := range strings.Split(to, ",") {
		who, err := resolvePerson(out.People, strings.TrimSpace(ref), "active")
		if err != nil {
			return "", err
		}
		ids = append(ids, strconv.Itoa(who.ID))
	}
	return strings.Join(ids, ","), nil
}

func cmdRemind(ctx *context, args []string) error {
	p, err := parseFlags(args, []string{"desc", "due", "at", "to"}, []string{"org"})
	if err != nil {
		return err
	}
	if len(p.args) != 1 {
		return fmt.Errorf("usage: rmgr %s", commands["remind"].usage)
	}
	if p.values["due"] == "" {
		return errors.New("a reminder needs a date: --due YYYY-MM-DD")
	}
	scope := "private"
	if p.bools["org"] {
		scope = "org"
	}
	var out struct{ ID int }
	if p.values["to"] != "" && scope != "org" {
		return errors.New("--to is for organization reminders; add --org")
	}
	to, err := audience(ctx, p.values["to"])
	if err != nil {
		return err
	}
	body := map[string]string{"title": p.args[0], "description": p.values["desc"], "due": p.values["due"], "time": p.values["at"], "scope": scope, "to": to}
	if err := ctx.call("POST", "/api/v1/reminders", body, &out); err != nil {
		return err
	}
	report(ctx, fmt.Sprintf("Added reminder %d.", out.ID), map[string]any{"id": out.ID})
	return nil
}

func cmdReminder(ctx *context, args []string) error {
	verb, rest, err := subcommand(args, commands["reminder"].usage, "edit", "done", "undo", "rm")
	if err != nil {
		return err
	}
	p, err := parseFlags(rest, []string{"title", "desc", "due", "at", "to"}, []string{"org", "yes", "all-day"})
	if err != nil {
		return err
	}
	if len(p.args) != 1 {
		return fmt.Errorf("usage: rmgr %s", commands["reminder"].usage)
	}
	id, err := positiveID(p.args[0])
	if err != nil {
		return err
	}
	path := fmt.Sprintf("/api/v1/reminders/%d%s", id, scopeQuery(p))
	switch verb {
	case "edit":
		body := map[string]any{}
		for flag, field := range map[string]string{"title": "title", "desc": "description", "due": "due", "at": "time"} {
			if v, ok := p.values[flag]; ok {
				body[field] = v
			}
		}
		if p.bools["all-day"] {
			body["time"] = ""
		}
		if v, ok := p.values["to"]; ok {
			if !p.bools["org"] {
				return errors.New("--to is for organization reminders; add --org")
			}
			to, err := audience(ctx, v)
			if err != nil {
				return err
			}
			body["to"] = to
		}
		if len(body) == 0 {
			return errors.New("nothing to change; give --title, --desc, --due, --at, --all-day or --to")
		}
		err = ctx.call("PATCH", path, body, nil)
	case "done", "undo":
		err = ctx.call("PATCH", path, map[string]bool{"done": verb == "done"}, nil)
	case "rm":
		if err := confirm(p, fmt.Sprintf("Delete reminder %d?", id)); err != nil {
			return err
		}
		err = ctx.call("DELETE", path, nil, nil)
	}
	if err == nil {
		report(ctx, map[string]string{"edit": "Updated.", "done": "Ticked.", "undo": "Unticked.", "rm": "Deleted."}[verb], nil)
	}
	return err
}

// Notes: the web editor stores HTML; the CLI edits them as plain lines.
var formatting = regexp.MustCompile(`(?i)<(b|strong|i|em|u|ul|ol)\b`)

func textToHTML(text string) string {
	var b strings.Builder
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			b.WriteString("<div><br></div>")
		} else {
			b.WriteString("<div>" + html.EscapeString(line) + "</div>")
		}
	}
	return b.String()
}

func cmdNote(ctx *context, args []string) error {
	if len(args) == 1 {
		return showNote(ctx, args[0])
	}
	verb, rest, err := subcommand(args, commands["note"].usage, "new", "edit", "rename", "move", "rm")
	if err != nil {
		return err
	}
	p, err := parseFlags(rest, []string{"to", "from"}, []string{"yes"})
	if err != nil {
		return err
	}
	if verb == "new" {
		if len(p.args) > 1 {
			return errors.New(`usage: rmgr note new ["title"]`)
		}
		body := map[string]string{}
		if len(p.args) == 1 {
			body["title"] = p.args[0]
		}
		var out struct{ ID int }
		if err := ctx.call("POST", "/api/v1/notes", body, &out); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Created note %d. Write in it with: rmgr note edit %d", out.ID, out.ID), map[string]any{"id": out.ID})
		return nil
	}
	if len(p.args) < 1 {
		return fmt.Errorf("usage: rmgr %s", commands["note"].usage)
	}
	id, err := positiveID(p.args[0])
	if err != nil {
		return err
	}
	path := fmt.Sprintf("/api/v1/notes/%d", id)
	switch verb {
	case "rename":
		if len(p.args) != 2 {
			return errors.New(`usage: rmgr note rename ID "title"`)
		}
		err = ctx.call("PATCH", path, map[string]string{"title": p.args[1]}, nil)
		if err == nil {
			report(ctx, "Renamed.", nil)
		}
	case "move":
		to, perr := strconv.Atoi(p.values["to"])
		if perr != nil || to < 1 {
			return errors.New("give the new position with --to N")
		}
		err = ctx.call("PATCH", path, map[string]int{"position": to}, nil)
		if err == nil {
			report(ctx, fmt.Sprintf("Moved to position %d.", to), nil)
		}
	case "rm":
		if err := confirm(p, fmt.Sprintf("Delete note %d? This cannot be undone.", id)); err != nil {
			return err
		}
		err = ctx.call("DELETE", path, nil, nil)
		if err == nil {
			report(ctx, "Deleted.", nil)
		}
	case "edit":
		err = editNote(ctx, p, id, path)
	}
	return err
}

// editNote replaces a note's text from --from FILE ("-" for standard input) or by opening $EDITOR.
func editNote(ctx *context, p *parsed, id int, path string) error {
	var out struct {
		Note struct{ Title, Content string }
	}
	if err := ctx.call("GET", path, nil, &out); err != nil {
		return err
	}
	if formatting.MatchString(out.Note.Content) {
		if err := confirm(p, "This note has bold, italic, underline or lists, which the terminal cannot keep. Edit it as plain text anyway?"); err != nil {
			return err
		}
	}
	old := htmlToText(out.Note.Content)
	var text string
	if from, ok := p.values["from"]; ok {
		var data []byte
		var err error
		if from == "-" {
			data, err = io.ReadAll(io.LimitReader(os.Stdin, 200_000))
		} else {
			data, err = os.ReadFile(from)
		}
		if err != nil {
			return err
		}
		text = string(data)
	} else {
		tmp, err := os.CreateTemp("", fmt.Sprintf("rmgr-note-%d-*.txt", id))
		if err != nil {
			return err
		}
		defer os.Remove(tmp.Name())
		if _, err := tmp.WriteString(old + "\n"); err != nil {
			return err
		}
		tmp.Close()
		editor := firstNonEmpty(os.Getenv("VISUAL"), os.Getenv("EDITOR"), "nano")
		if _, err := exec.LookPath(editor); err != nil && !strings.Contains(editor, " ") {
			editor = "vi"
		}
		cmd := exec.Command("sh", "-c", editor+` "$1"`, "sh", tmp.Name())
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("the editor failed: %v", err)
		}
		data, err := os.ReadFile(tmp.Name())
		if err != nil {
			return err
		}
		text = string(data)
	}
	if strings.TrimSpace(text) == strings.TrimSpace(old) {
		report(ctx, "No changes.", nil)
		return nil
	}
	if err := ctx.call("PATCH", path, map[string]string{"content": textToHTML(text)}, nil); err != nil {
		return err
	}
	report(ctx, fmt.Sprintf("Saved %q.", out.Note.Title), nil)
	return nil
}
