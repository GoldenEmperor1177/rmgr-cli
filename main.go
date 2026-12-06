// Command rmgr is the command-line client for Resource Manager.
package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// Set at build time with -ldflags "-X main.version=v0.0.16".
var version = "dev"

// Exit codes, documented for scripts and AI agents.
const (
	exitOK        = 0
	exitError     = 1
	exitSignedOut = 2
	exitForbidden = 3
	exitNotFound  = 4
)

type command struct {
	usage string
	run   func(*context, []string) error
}

var commands map[string]command

// Filled in init, because the commands read their own usage text.
func init() {
	commands = map[string]command{
		"login":     {"login [--server URL] [--no-browser]", cmdLogin},
		"logout":    {"logout", cmdLogout},
		"whoami":    {"whoami", cmdWhoami},
		"sessions":  {"sessions [--all] | sessions revoke ID", cmdSessions},
		"update":    {"update", cmdUpdate},
		"version":   {"version", cmdVersion},
		"dashboard": {"dashboard", cmdDashboard},
		"projects":  {"projects [--type client|experimental]", cmdProjects},
		"project":   {"project P | project new \"name\" [--type client|experimental] | project rename P \"name\" | project type P client|experimental | project status P auto|paused|parked|completed | project readonly P on|off | project rm P", cmdProject},
		"point":     {"point done|undo|rm P POINT | point add P \"name\" --share N [--due DATE] | point edit P POINT [--name] [--share] [--due|--no-due] | point move P POINT --to N", cmdPoint},
		"task":      {"task add P \"text\" [--due DATE] | task done|undo|rm P ID", cmdTask},
		"goal":      {"goal add P \"text\" [--due DATE] | goal done|undo P ID", cmdGoal},
		"notice":    {"notice add P \"text\"", cmdNotice},
		"say":       {"say P \"message\"", cmdSay},
		"member":    {"member add|rm P USER", cmdMember},
		"manager":   {"manager set|unset P USER", cmdAdmin},
		"admin":     {"admin set|unset P USER (same as manager)", cmdAdmin},
		"remind":    {"remind \"title\" --due DATE [--at HH:MM] [--desc TEXT] [--org [--to everyone|USER,USER]]", cmdRemind},
		"reminder":  {"reminder edit ID [--title] [--desc] [--due] [--at HH:MM|--all-day] [--org [--to everyone|USER,USER]] | reminder done|undo|rm ID [--org]", cmdReminder},
		"user":      {"user add EMAIL --name \"...\" [--role subadmin] | user edit USER [--name] [--email] [--role agent|subadmin] [--password] | user sales USER on|off | user disable|enable|rm USER", cmdUser},
		"sub":       {"sub add P POINT \"title\" [--for USER] | sub edit P SUB [--title] [--for USER|anyone] | sub done|undo|rm P SUB", cmdSub},
		"leads":     {"leads [--all | --status STATUS]", cmdLeads},
		"lead":      {"lead L | lead new \"name\" [--company] [--role] [--email] [--phone] [--source] [--req] [--notes] [--posted DATE] [--next TEXT] [--next-date DATE] [--owner USER] [--from-brm CONNECTION] | lead edit L [same options, --name] | lead status L STATUS | lead assign L USER | lead log L \"what\" [--via email] [--on DATE] | lead unlog L ENTRY | lead point add|edit|done|undo|move|rm L ... | lead sub add|edit|done|undo|rm L ... | lead rm L", cmdLead},
		"brm":       {"brm | brm show T | brm new \"name\" [--kind] [--status] [--summary] | brm edit T [--name] [--kind] [--status] [--summary] | brm log T --via CHANNEL [--on DATE] [--at HH:MM] [--with NAME] [--as direct|peer|referral|alternative] [--outcome TEXT] [--remarks TEXT] [--after CONNECTION | --from-link LINK] [--line NAME] [--merge CONNECTION] | brm conn T edit|rm CONNECTION [options, --after, --from-link, --no-merge] | brm link T CONNECTION --to T2[,T3] [--note TEXT] | brm unlink T LINK | brm handoff T CONNECTION \"project\" [--type client|experimental] | brm rm T", cmdBrm},
		"points":    {"points P | points [--for USER|me] [--overdue|--today|--week|--no-date] [--done|--all] [--unassigned] [--projects|--leads] [--project P] [--lead L] [-n N] | points summary", cmdPoints},
		"members":   {"members P", cmdMembers},
		"history":   {"history P [-n 100] [--before ID]", cmdHistory},
		"board":     {"board P [notice|task|goal] | board rm P ID", cmdBoard},
		"chat":      {"chat P [-n 50] [--before ID] [--follow]", cmdChat},
		"calendar":  {"calendar [--from DATE] [--to DATE] [--org]", cmdCalendar},
		"reminders": {"reminders [--org]", cmdReminders},
		"todos":     {"todos [--org]", cmdTodos},
		"todo":      {"todo add \"title\" [--due DATE] [--at HH:MM] [--notes TEXT] [--org --for USER|me] [--brm CONNECTION] | todo edit ID [--title] [--notes] [--due] [--at] [--no-date] [--org [--for USER]] | todo done|undo|rm ID [--org]", cmdTodo},
		"gh":        {"gh [METHOD] PATH [-f key=value]... [--input FILE|-]", cmdGh},
		"repos":     {"repos P", cmdRepos},
		"repo":      {"repo link|unlink P owner/name", cmdRepo},
		"notes":     {"notes", cmdNotes},
		"note":      {"note ID | note new [\"title\"] | note edit ID [--from FILE|-] | note rename ID \"title\" | note move ID --to N | note rm ID", cmdNote},
		"users":     {"users", cmdUsers},
		"people":    {"people [search]", cmdPeople},
	}
}

var order = []string{"login", "logout", "whoami", "sessions", "update", "version", "dashboard", "projects", "project", "points", "point", "sub", "members", "member", "manager", "history", "board", "task", "goal", "notice", "chat", "say", "calendar", "reminders", "remind", "reminder", "todos", "todo", "notes", "note", "people", "users", "user", "leads", "lead", "brm", "repos", "repo", "gh"}

func usage() {
	fmt.Print("rmgr: the Resource Manager command line\n\nUsage: rmgr COMMAND [arguments] [--json]\n\n")
	for _, name := range order {
		fmt.Printf("  rmgr %s\n", commands[name].usage)
	}
	fmt.Println(`
P is a project id or a unique part of its name. POINT is its number in "rmgr points P" or part of its title.
SUB is a sub-point's id, shown as s12 under its point. L is a lead and T a BRM ticket: an id or part of the name.
Sales is for the Sales team the platform admin chooses; BRM is the platform admin's.
USER is an id, an email or a unique part of a name. Dates are YYYY-MM-DD.
Deleting asks first; --yes skips the question. Passwords are only ever typed at a hidden prompt.
gh, repos and repo use the platform admin's GitHub account connected in Resource Manager.
--json prints exact JSON. Exit codes: 0 ok, 1 error, 2 not signed in, 3 not allowed, 4 not found.
RMGR_SERVER and RMGR_TOKEN override the saved server and sign-in.`)
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		usage()
		return
	}
	cmd, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(os.Stderr, "rmgr: unknown command %q. Run: rmgr help\n", args[0])
		os.Exit(exitError)
	}
	ctx, rest := newContext(args[1:])
	if err := cmd.run(ctx, rest); err != nil {
		var apiErr *apiError
		code := exitError
		if errors.As(err, &apiErr) {
			code = apiErr.exitCode()
		}
		if ctx.json {
			printJSON(map[string]any{"error": strings.TrimSpace(err.Error()), "exit": code})
		} else {
			fmt.Fprintln(os.Stderr, "rmgr:", err)
		}
		os.Exit(code)
	}
}
