package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// fieldValue reads -f values the way gh api does: numbers, true/false and null become JSON, the rest stays text.
func fieldValue(v string) any {
	if v == "true" || v == "false" {
		return v == "true"
	}
	if v == "null" {
		return nil
	}
	if n, err := strconv.ParseFloat(v, 64); err == nil && !strings.HasPrefix(v, "0") || v == "0" {
		return n
	}
	return v
}

// cmdGh forwards one request to the GitHub API through RM, as the platform admin's connected account.
func cmdGh(ctx *context, args []string) error {
	var fields []string
	var input string
	var rest []string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "-f" || args[i] == "--field":
			if i+1 >= len(args) {
				return errors.New("-f needs key=value")
			}
			i++
			fields = append(fields, args[i])
		case args[i] == "--input":
			if i+1 >= len(args) {
				return errors.New("--input needs a file, or - for standard input")
			}
			i++
			input = args[i]
		case strings.HasPrefix(args[i], "-") && args[i] != "-":
			return fmt.Errorf("unknown option %s", args[i])
		default:
			rest = append(rest, args[i])
		}
	}
	method, path := "GET", ""
	switch len(rest) {
	case 1:
		path = rest[0]
	case 2:
		method, path = strings.ToUpper(rest[0]), rest[1]
	default:
		return fmt.Errorf("usage: rmgr %s", commands["gh"].usage)
	}
	path = strings.TrimPrefix(path, "https://api.github.com")
	if strings.Contains(path, "://") {
		return errors.New("give a GitHub API path such as /repos/owner/name/issues, not a web address")
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	values := map[string]any{}
	for _, f := range fields {
		k, v, ok := strings.Cut(f, "=")
		if !ok || k == "" {
			return fmt.Errorf("%q is not key=value", f)
		}
		values[k] = fieldValue(v)
	}
	call := map[string]any{"method": method, "path": path}
	if method == "GET" {
		if len(values) > 0 {
			call["query"] = values
		}
	} else if input != "" {
		var data []byte
		var err error
		if input == "-" {
			data, err = io.ReadAll(io.LimitReader(os.Stdin, 10<<20))
		} else {
			data, err = os.ReadFile(input)
		}
		if err != nil {
			return err
		}
		var body any
		if err := json.Unmarshal(data, &body); err != nil {
			return errors.New("--input must be JSON")
		}
		call["body"] = body
	} else if len(values) > 0 {
		call["body"] = values
	}
	var out struct {
		Status int             `json:"status"`
		OK     bool            `json:"ok"`
		Next   *string         `json:"next"`
		Data   json.RawMessage `json:"data"`
	}
	if err := ctx.call("POST", "/api/v1/github", call, &out); err != nil {
		return err
	}
	if ctx.json {
		printJSON(out)
	} else {
		var pretty any
		if json.Unmarshal(out.Data, &pretty) == nil {
			printJSON(pretty)
		} else {
			fmt.Println(string(out.Data))
		}
		if out.Next != nil {
			fmt.Fprintf(os.Stderr, "More: rmgr gh %s\n", *out.Next)
		}
	}
	if !out.OK {
		return fmt.Errorf("GitHub answered %d", out.Status)
	}
	return nil
}

func cmdRepos(ctx *context, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: rmgr %s", commands["repos"].usage)
	}
	id, err := resolveProject(ctx, args[0])
	if err != nil {
		return err
	}
	var out struct {
		Repos []string `json:"repos"`
	}
	if done, err := ctx.get(fmt.Sprintf("/api/v1/projects/%d/repos", id), &out); done || err != nil {
		return err
	}
	if len(out.Repos) == 0 {
		fmt.Println("No GitHub repos linked.")
		return nil
	}
	for _, r := range out.Repos {
		fmt.Println(r)
	}
	return nil
}

func cmdRepo(ctx *context, args []string) error {
	verb, rest, err := subcommand(args, commands["repo"].usage, "link", "unlink")
	if err != nil {
		return err
	}
	if len(rest) != 2 {
		return fmt.Errorf("usage: rmgr %s", commands["repo"].usage)
	}
	id, err := resolveProject(ctx, rest[0])
	if err != nil {
		return err
	}
	if verb == "link" {
		var out struct{ Repo string }
		if err := ctx.call("POST", fmt.Sprintf("/api/v1/projects/%d/repos", id), map[string]string{"repo": rest[1]}, &out); err != nil {
			return err
		}
		report(ctx, "Linked "+out.Repo+".", map[string]any{"repo": out.Repo})
		return nil
	}
	if err := ctx.call("DELETE", fmt.Sprintf("/api/v1/projects/%d/repos?repo=%s", id, urlEscape(rest[1])), nil, nil); err != nil {
		return err
	}
	report(ctx, "Unlinked "+rest[1]+".", nil)
	return nil
}

func urlEscape(s string) string { return url.QueryEscape(s) }
