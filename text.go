package main

import (
	"fmt"
	"html"
	"os"
	"regexp"
	"strconv"
	"strings"
	"text/tabwriter"
)

type table struct {
	w *tabwriter.Writer
}

func newTable(headers ...string) *table {
	t := &table{tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)}
	fmt.Fprintln(t.w, strings.Join(headers, "\t"))
	return t
}

func (t *table) row(cells ...any) {
	parts := make([]string, len(cells))
	for i, c := range cells {
		parts[i] = oneLine(fmt.Sprint(c))
	}
	fmt.Fprintln(t.w, strings.Join(parts, "\t"))
}

func (t *table) print() { t.w.Flush() }

// oneLine keeps a table cell on one line and drops control characters sent by the server.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || r == '\r' {
			return ' '
		}
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s)
}

// clean drops terminal control characters but keeps line breaks.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s)
}

func bar(percent int) string {
	percent = min(max(percent, 0), 100)
	filled := percent / 5
	return strings.Repeat("█", filled) + strings.Repeat("░", 20-filled) + fmt.Sprintf(" %3d%%", percent)
}

func positiveID(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%q is not an id", s)
	}
	return n, nil
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

var (
	breaks = regexp.MustCompile(`(?i)<br\s*/?>|</(p|div|h[1-6]|li|blockquote|pre|tr)>`)
	items  = regexp.MustCompile(`(?i)<li[^>]*>`)
	tags   = regexp.MustCompile(`<[^>]*>`)
	blank  = regexp.MustCompile(`\n{3,}`)
)

// htmlToText turns a note from the web editor into plain text for the terminal.
func htmlToText(s string) string {
	s = breaks.ReplaceAllString(s, "\n")
	s = items.ReplaceAllString(s, "- ")
	s = tags.ReplaceAllString(s, "")
	s = html.UnescapeString(strings.ReplaceAll(s, "&nbsp;", " "))
	return strings.TrimSpace(blank.ReplaceAllString(clean(s), "\n\n"))
}
