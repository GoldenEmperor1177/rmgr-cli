package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// tty reads answers from the terminal itself, so piped input is never taken as a yes.
func tty() (*os.File, error) {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, errors.New("this needs a terminal to confirm; add --yes to skip the question")
	}
	return f, nil
}

func ask(question string) (string, error) {
	f, err := tty()
	if err != nil {
		return "", err
	}
	defer f.Close()
	fmt.Fprint(f, question)
	line, err := bufio.NewReader(f).ReadString('\n')
	return strings.TrimSpace(line), err
}

// confirm asks a yes/no question unless --yes was given.
func confirm(p *parsed, question string) error {
	if p.bools["yes"] {
		return nil
	}
	answer, err := ask(question + " [y/N] ")
	if err != nil {
		return err
	}
	if a := strings.ToLower(answer); a != "y" && a != "yes" {
		return errors.New("cancelled")
	}
	return nil
}

// askPassword reads a password twice without echoing it. It is never taken from arguments.
func askPassword(label string) (string, error) {
	f, err := tty()
	if err != nil {
		return "", errors.New("a password can only be typed at a terminal")
	}
	defer f.Close()
	read := func(q string) (string, error) {
		fmt.Fprint(f, q)
		off := exec.Command("stty", "-echo")
		off.Stdin = f
		if err := off.Run(); err != nil {
			return "", errors.New("cannot hide typing on this terminal")
		}
		line, err := bufio.NewReader(f).ReadString('\n')
		on := exec.Command("stty", "echo")
		on.Stdin = f
		_ = on.Run()
		fmt.Fprintln(f)
		return strings.TrimRight(line, "\r\n"), err
	}
	first, err := read(label + ": ")
	if err != nil {
		return "", err
	}
	if len(first) < 8 {
		return "", errors.New("the password must be at least 8 characters")
	}
	second, err := read("Again: ")
	if err != nil {
		return "", err
	}
	if first != second {
		return "", errors.New("the passwords do not match")
	}
	return first, nil
}

// report prints a short confirmation, or JSON for scripts.
func report(ctx *context, message string, extra map[string]any) {
	if ctx.json {
		out := map[string]any{"ok": true}
		for k, v := range extra {
			out[k] = v
		}
		printJSON(out)
		return
	}
	fmt.Println(message)
}
