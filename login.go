package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

type user struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

// cmdLogin runs the device-code sign-in: the person approves the code in a browser
// where they are signed in, and this machine receives its own token. No password is typed here.
func cmdLogin(ctx *context, args []string) error {
	p, err := parseFlags(args, []string{"server"}, []string{"no-browser"})
	if err != nil {
		return err
	}
	if err := p.need(0, commands["login"].usage); err != nil {
		return err
	}
	server := firstNonEmpty(p.values["server"], os.Getenv("RMGR_SERVER"), ctx.config.Server)
	if server == "" {
		return errors.New("which server? Run: rmgr login --server URL (the address is on the Docs page)")
	}
	if server, err = checkServer(server); err != nil {
		return err
	}
	ctx.server, ctx.token = server, ""

	machine, _ := os.Hostname()
	var start struct {
		DeviceCode              string `json:"device_code"`
		UserCode                string `json:"user_code"`
		VerificationURI         string `json:"verification_uri"`
		VerificationURIComplete string `json:"verification_uri_complete"`
		ExpiresIn               int    `json:"expires_in"`
		Interval                int    `json:"interval"`
	}
	if err := ctx.call("POST", "/api/cli/device", map[string]string{"machine": machine}, &start); err != nil {
		return err
	}
	if ctx.json {
		printJSON(map[string]any{"verification_uri": start.VerificationURI, "user_code": start.UserCode, "expires_in": start.ExpiresIn})
	} else {
		fmt.Printf("Open  %s\nCode  %s   (expires in %d minutes)\n\n", start.VerificationURI, start.UserCode, start.ExpiresIn/60)
	}
	if !p.bools["no-browser"] && !ctx.json && openBrowser(start.VerificationURIComplete) {
		fmt.Println("Opened your browser. Check the code matches, then approve.")
	}
	if !ctx.json {
		fmt.Println("Waiting for approval...")
	}

	interval := time.Duration(max(start.Interval, 2)) * time.Second
	deadline := time.Now().Add(time.Duration(start.ExpiresIn) * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(interval)
		var done struct {
			AccessToken string `json:"access_token"`
			User        user   `json:"user"`
		}
		err := ctx.call("POST", "/api/cli/token", map[string]string{"device_code": start.DeviceCode}, &done)
		var apiErr *apiError
		if errors.As(err, &apiErr) && apiErr.code == "authorization_pending" {
			continue
		}
		if errors.As(err, &apiErr) && apiErr.code == "access_denied" {
			return errors.New("the sign-in was denied in the browser")
		}
		if errors.As(err, &apiErr) && apiErr.code == "expired_token" {
			return errors.New("the code expired. Run: rmgr login")
		}
		if err != nil {
			return err
		}
		if err := saveConfig(config{Server: server, Token: done.AccessToken}); err != nil {
			return fmt.Errorf("signed in, but could not save the sign-in: %v", err)
		}
		if ctx.json {
			printJSON(map[string]any{"user": done.User, "server": server})
		} else {
			fmt.Printf("Signed in as %s (%s) on %s.\n", done.User.Name, roleName(done.User.Role), server)
		}
		return nil
	}
	return errors.New("the code expired. Run: rmgr login")
}

// openBrowser tries the Windows browser from WSL, or the desktop's browser on Linux.
func openBrowser(url string) bool {
	var candidates [][]string
	if data, err := os.ReadFile("/proc/version"); err == nil && strings.Contains(strings.ToLower(string(data)), "microsoft") {
		candidates = [][]string{{"wslview", url}, {"rundll32.exe", "url.dll,FileProtocolHandler", url}}
	} else if os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" {
		candidates = [][]string{{"xdg-open", url}}
	}
	for _, c := range candidates {
		if path, err := exec.LookPath(c[0]); err == nil {
			cmd := exec.Command(path, c[1:]...)
			if cmd.Start() == nil {
				go cmd.Wait()
				return true
			}
		}
	}
	return false
}

func roleName(role string) string {
	switch role {
	case "admin":
		return "platform admin"
	case "subadmin":
		return "sub-admin"
	}
	return role
}

func cmdLogout(ctx *context, args []string) error {
	if len(args) > 0 {
		return fmt.Errorf("usage: rmgr logout")
	}
	err := ctx.call("DELETE", "/api/v1/session", nil, nil)
	var apiErr *apiError
	if err != nil && !(errors.As(err, &apiErr) && apiErr.status == 401) {
		return fmt.Errorf("could not sign out on the server: %v", err)
	}
	if err := saveConfig(config{Server: ctx.config.Server}); err != nil {
		return err
	}
	if ctx.json {
		printJSON(map[string]bool{"ok": true})
	} else {
		fmt.Println("Signed out. This machine's session is revoked.")
	}
	return nil
}

func cmdWhoami(ctx *context, args []string) error {
	if len(args) > 0 {
		return fmt.Errorf("usage: rmgr whoami")
	}
	var me struct {
		User         user `json:"user"`
		ProjectAdmin bool `json:"projectAdmin"`
	}
	if done, err := ctx.get("/api/v1/me", &me); done || err != nil {
		return err
	}
	role := roleName(me.User.Role)
	if me.User.Role == "agent" && me.ProjectAdmin {
		role += ", project manager"
	}
	fmt.Printf("%s <%s>\nRole    %s\nServer  %s\n", me.User.Name, me.User.Email, role, ctx.server)
	return nil
}

func cmdSessions(ctx *context, args []string) error {
	p, err := parseFlags(args, nil, []string{"all"})
	if err != nil {
		return err
	}
	if len(p.args) > 0 && p.args[0] == "revoke" {
		if err := p.need(2, "sessions revoke ID"); err != nil {
			return err
		}
		id, err := positiveID(p.args[1])
		if err != nil {
			return err
		}
		if err := ctx.call("DELETE", fmt.Sprintf("/api/v1/sessions/%d", id), nil, nil); err != nil {
			return err
		}
		if ctx.json {
			printJSON(map[string]bool{"ok": true})
		} else {
			fmt.Println("Revoked.")
		}
		return nil
	}
	if err := p.need(0, commands["sessions"].usage); err != nil {
		return err
	}
	path := "/api/v1/sessions"
	if p.bools["all"] {
		path += "?all=1"
	}
	var out struct {
		Current  int `json:"current"`
		Sessions []struct {
			ID      int    `json:"id"`
			Machine string `json:"machine"`
			IP      string `json:"ip"`
			Created string `json:"created"`
			Used    string `json:"used"`
			Name    string `json:"name"`
		} `json:"sessions"`
	}
	if done, err := ctx.get(path, &out); done || err != nil {
		return err
	}
	t := newTable("ID", "PERSON", "MACHINE", "ADDRESS", "SIGNED IN", "LAST USED", "")
	for _, s := range out.Sessions {
		mark := ""
		if s.ID == out.Current {
			mark = "this machine"
		}
		t.row(s.ID, s.Name, s.Machine, s.IP, s.Created, s.Used, mark)
	}
	t.print()
	return nil
}

func cmdVersion(ctx *context, args []string) error {
	if ctx.json {
		printJSON(map[string]string{"version": version})
	} else {
		fmt.Println("rmgr", version)
	}
	return nil
}
