package main

import (
	"fmt"
	"strconv"
	"strings"
)

// parsed holds a command's flags and the words left over.
type parsed struct {
	values map[string]string
	bools  map[string]bool
	args   []string
}

// parseFlags reads --name value, --name=value, -n value and boolean --name.
func parseFlags(args []string, valued []string, boolean []string) (*parsed, error) {
	p := &parsed{values: map[string]string{}, bools: map[string]bool{}}
	isValued := map[string]bool{}
	for _, v := range valued {
		isValued[v] = true
	}
	isBool := map[string]bool{}
	for _, b := range boolean {
		isBool[b] = true
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			p.args = append(p.args, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" || isNumber(a) {
			p.args = append(p.args, a)
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimLeft(a, "-"), "=")
		switch {
		case isBool[name] && !hasValue:
			p.bools[name] = true
		case isValued[name]:
			if !hasValue {
				if i+1 >= len(args) {
					return nil, fmt.Errorf("%s needs a value", a)
				}
				i++
				value = args[i]
			}
			p.values[name] = value
		default:
			return nil, fmt.Errorf("unknown option %s", a)
		}
	}
	return p, nil
}

func isNumber(s string) bool {
	_, err := strconv.Atoi(s)
	return err == nil
}

func (p *parsed) number(name string, fallback int) (int, error) {
	v, ok := p.values[name]
	if !ok {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("-%s takes a positive number", name)
	}
	return n, nil
}

func (p *parsed) need(count int, usage string) error {
	if len(p.args) < count {
		return fmt.Errorf("usage: rmgr %s", usage)
	}
	if len(p.args) > count {
		return fmt.Errorf("unexpected %q. Usage: rmgr %s", p.args[count], usage)
	}
	return nil
}
