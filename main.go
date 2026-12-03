// Command rmgr is the command-line client for Resource Manager.
package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// Set at build time with -ldflags "-X main.version=v1.2.3".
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
		"projects":  {"projects", cmdProjects},
		"project":   {"project P", cmdProject},
		"points":    {"points P", cmdPoints},
		"members":   {"members P", cmdMembers},
		"history":   {"history P [-n 100] [--before ID]", cmdHistory},
		"board":     {"board P [notice|task|goal]", cmdBoard},
		"chat":      {"chat P [-n 50] [--before ID] [--follow]", cmdChat},
		"calendar":  {"calendar [--from DATE] [--to DATE] [--org]", cmdCalendar},
		"reminders": {"reminders [--org]", cmdReminders},
		"notes":     {"notes", cmdNotes},
		"note":      {"note ID", cmdNote},
		"users":     {"users", cmdUsers},
		"people":    {"people [search]", cmdPeople},
	}
}

var order = []string{"login", "logout", "whoami", "sessions", "update", "version", "dashboard", "projects", "project", "points", "members", "history", "board", "chat", "calendar", "reminders", "notes", "note", "people", "users"}

func usage() {
	fmt.Print("rmgr: the Resource Manager command line\n\nUsage: rmgr COMMAND [arguments] [--json]\n\n")
	for _, name := range order {
		fmt.Printf("  rmgr %s\n", commands[name].usage)
	}
	fmt.Println(`
P is a project id or a unique part of its name. Dates are YYYY-MM-DD.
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
