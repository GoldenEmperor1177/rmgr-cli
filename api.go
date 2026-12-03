package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type context struct {
	json   bool
	config config
	server string
	token  string
	http   *http.Client
}

// newContext takes the --json flag from anywhere on the line and loads the saved sign-in.
func newContext(args []string) (*context, []string) {
	ctx := &context{config: loadConfig(), http: &http.Client{Timeout: 30 * time.Second}}
	var rest []string
	for _, a := range args {
		if a == "--json" {
			ctx.json = true
		} else {
			rest = append(rest, a)
		}
	}
	ctx.server = firstNonEmpty(os.Getenv("RMGR_SERVER"), ctx.config.Server)
	ctx.token = firstNonEmpty(os.Getenv("RMGR_TOKEN"), ctx.config.Token)
	return ctx, rest
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

type apiError struct {
	status  int
	code    string
	message string
}

func (e *apiError) Error() string { return e.message }

func (e *apiError) exitCode() int {
	switch e.status {
	case 401:
		return exitSignedOut
	case 403:
		return exitForbidden
	case 404:
		return exitNotFound
	}
	return exitError
}

var errSignedOut = &apiError{status: 401, code: "unauthorized", message: "not signed in. Run: rmgr login --server URL"}

// call sends a request and decodes the JSON answer into out.
func (ctx *context) call(method, path string, body any, out any) error {
	if ctx.server == "" {
		return errSignedOut
	}
	server, err := checkServer(ctx.server)
	if err != nil {
		return err
	}
	var reader io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, server+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "rmgr/"+version)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if ctx.token != "" && strings.HasPrefix(path, "/api/v1/") {
		req.Header.Set("Authorization", "Bearer "+ctx.token)
	}
	res, err := ctx.http.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach %s: %v", server, err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 400 {
		var e struct{ Error, Message string }
		if json.Unmarshal(data, &e) != nil || e.Error == "" {
			return &apiError{status: res.StatusCode, code: "http", message: fmt.Sprintf("the server answered %s", res.Status)}
		}
		message := e.Message
		if message == "" {
			message = e.Error
		}
		if res.StatusCode == 401 && strings.HasPrefix(path, "/api/v1/") {
			message = "not signed in, or this machine was signed out. Run: rmgr login"
		}
		return &apiError{status: res.StatusCode, code: e.Error, message: message}
	}
	if out == nil {
		return nil
	}
	if raw, ok := out.(*json.RawMessage); ok {
		*raw = data
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return errors.New("the server sent an answer this version of rmgr does not understand. Run: rmgr update")
	}
	return nil
}

// get fetches a path; with --json it prints the server's answer as is and returns done=true.
func (ctx *context) get(path string, out any) (done bool, err error) {
	if ctx.json {
		var raw json.RawMessage
		if err := ctx.call("GET", path, nil, &raw); err != nil {
			return true, err
		}
		os.Stdout.Write(raw)
		fmt.Println()
		return true, nil
	}
	return false, ctx.call("GET", path, nil, out)
}

func printJSON(v any) {
	data, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(data))
}
