package main

import "testing"

func TestCheckServer(t *testing.T) {
	ok := map[string]string{
		"https://rm.example.com/":  "https://rm.example.com",
		"http://127.0.0.1:3200":    "http://127.0.0.1:3200",
		"http://localhost:3200/x/": "http://localhost:3200",
	}
	for in, want := range ok {
		if got, err := checkServer(in); err != nil || got != want {
			t.Errorf("checkServer(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"http://rm.example.com", "rm.example.com", "ftp://x", ""} {
		if _, err := checkServer(in); err == nil {
			t.Errorf("checkServer(%q) accepted", in)
		}
	}
}

func TestParseFlags(t *testing.T) {
	p, err := parseFlags([]string{"web", "-n", "5", "--before=9", "--follow"}, []string{"n", "before"}, []string{"follow"})
	if err != nil || p.args[0] != "web" || p.values["n"] != "5" || p.values["before"] != "9" || !p.bools["follow"] {
		t.Fatalf("parseFlags: %+v %v", p, err)
	}
	if _, err := parseFlags([]string{"--nope"}, nil, nil); err == nil {
		t.Error("unknown flag accepted")
	}
	if _, err := parseFlags([]string{"-n"}, []string{"n"}, nil); err == nil {
		t.Error("missing value accepted")
	}
}

func TestHTMLToText(t *testing.T) {
	got := htmlToText("<p>Hello &amp; <b>bye</b></p><ul><li>one</li><li>two</li></ul>\x1b[31m")
	want := "Hello & bye\n- one\n- two\n[31m"
	if got != want {
		t.Errorf("htmlToText = %q, want %q", got, want)
	}
}
