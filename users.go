package main

import (
	"errors"
	"fmt"
)

func allUsers(ctx *context) ([]person, error) {
	var out struct{ Users []person }
	if err := ctx.call("GET", "/api/v1/users", nil, &out); err != nil {
		return nil, err
	}
	return out.Users, nil
}

func cmdUser(ctx *context, args []string) error {
	usage := commands["user"].usage
	verb, rest, err := subcommand(args, usage, "add", "edit", "sales", "disable", "enable", "rm")
	if err != nil {
		return err
	}
	p, err := parseFlags(rest, []string{"name", "email", "role"}, []string{"password", "yes"})
	if err != nil {
		return err
	}
	if len(p.args) != 1 && !(verb == "sales" && len(p.args) == 2) {
		return fmt.Errorf("usage: rmgr %s", usage)
	}
	if verb == "add" {
		if p.values["name"] == "" {
			return errors.New(`give the person's name with --name "..."`)
		}
		role := firstNonEmpty(p.values["role"], "agent")
		if role != "agent" && role != "subadmin" {
			return errors.New("--role is agent or subadmin")
		}
		password, err := askPassword("Password for " + p.args[0])
		if err != nil {
			return err
		}
		var out struct{ ID int }
		body := map[string]string{"email": p.args[0], "name": p.values["name"], "password": password, "role": role}
		if err := ctx.call("POST", "/api/v1/users", body, &out); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Created %s %d, %s.", roleName(role), out.ID, p.values["name"]), map[string]any{"id": out.ID})
		return nil
	}
	users, err := allUsers(ctx)
	if err != nil {
		return err
	}
	who, err := resolvePerson(users, p.args[0], "")
	if err != nil {
		return err
	}
	path := fmt.Sprintf("/api/v1/users/%d", who.ID)
	switch verb {
	case "sales":
		if len(p.args) != 2 || (p.args[1] != "on" && p.args[1] != "off") {
			return errors.New("usage: rmgr user sales USER on|off")
		}
		if err := ctx.call("PATCH", path, map[string]any{"sales": p.args[1] == "on"}, nil); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("%s is %s the Sales team.", who.Name, map[bool]string{true: "now on", false: "no longer on"}[p.args[1] == "on"]), nil)
		return nil
	case "edit":
		body := map[string]any{}
		if v, ok := p.values["name"]; ok {
			body["name"] = v
		}
		if v, ok := p.values["email"]; ok {
			body["email"] = v
		}
		if v, ok := p.values["role"]; ok {
			if v != "agent" && v != "subadmin" {
				return errors.New("--role is agent or subadmin")
			}
			body["role"] = v
		}
		if p.bools["password"] {
			password, err := askPassword("New password for " + who.Name)
			if err != nil {
				return err
			}
			body["password"] = password
		}
		if len(body) == 0 {
			return errors.New("nothing to change; give --name, --email, --role or --password")
		}
		if err := ctx.call("PATCH", path, body, nil); err != nil {
			return err
		}
		message := fmt.Sprintf("Updated %s.", firstNonEmpty(p.values["name"], who.Name))
		if p.bools["password"] {
			message += " They are signed out everywhere."
		}
		report(ctx, message, nil)
	case "disable", "enable":
		if verb == "disable" {
			if err := confirm(p, fmt.Sprintf("Deactivate %s? They are signed out everywhere and cannot sign in.", who.Name)); err != nil {
				return err
			}
		}
		if err := ctx.call("PATCH", path, map[string]bool{"active": verb == "enable"}, nil); err != nil {
			return err
		}
		report(ctx, map[string]string{"disable": "Deactivated ", "enable": "Reactivated "}[verb]+who.Name+".", nil)
	case "rm":
		if err := confirm(p, fmt.Sprintf("Delete %s? Their name stays on past work, but they lose access for good.", who.Name)); err != nil {
			return err
		}
		if err := ctx.call("DELETE", path, nil, nil); err != nil {
			return err
		}
		report(ctx, fmt.Sprintf("Deleted %s.", who.Name), nil)
	}
	return nil
}
