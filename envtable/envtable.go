// Package envtable makes the table of environment variables a service
// plugin hands steps, as its README lists it between its env markers, and
// checks a README against it. Its rows come from the plugin's descriptor,
// so a README never says other than what a step gets.
package envtable

import (
	"errors"
	"fmt"
	"strings"
)

// The markers a README keeps the table between.
const (
	Begin = "<!-- env:begin -->"
	End   = "<!-- env:end -->"
)

// The ways a value writes, as the descriptor says them.
const (
	WritesNever     = "never"
	WritesAlways    = "always"
	WritesWithWrite = "with_write"
)

// Row is one value a step gets.
type Row struct {
	// Vars are its default variable names.
	Vars []string
	// Name is the value's name in the descriptor; What says what it holds.
	Name string
	What string
	// File is a value written to a file, whose path is the variable.
	File   bool
	Secret bool
	Writes string
}

// ErrTable is a README whose table isn't the descriptor's.
var ErrTable = errors.New("env table")

// Table is the Markdown table of rows, one per value in their order.
func Table(rows []Row) string {
	var b strings.Builder

	b.WriteString("| Variable | What it holds | Secret | Writes |\n|---|---|---|---|\n")

	for _, r := range rows {
		vars := make([]string, 0, len(r.Vars))
		for _, v := range r.Vars {
			vars = append(vars, "`"+v+"`")
		}

		what := r.Name
		if r.What != "" {
			what += ": " + lowerFirst(r.What)
		}

		if r.File {
			what = "a file: " + what
		}

		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", strings.Join(vars, ", "), escape(what), yesNo(r.Secret), writes(r.Writes))
	}

	return b.String()
}

func lowerFirst(s string) string {
	if s == "" || strings.HasPrefix(s, "S3") || len(s) > 1 && s[1] >= 'A' && s[1] <= 'Z' {
		return s
	}

	return strings.ToLower(s[:1]) + s[1:]
}

func escape(s string) string { return strings.ReplaceAll(s, "|", `\|`) }

func yesNo(b bool) string {
	if b {
		return "yes"
	}

	return "no"
}

func writes(w string) string {
	switch w {
	case WritesAlways:
		return "yes"
	case WritesWithWrite:
		return "with write access"
	default:
		return "no"
	}
}

// Duplicate names a variable two rows set, or "".
func Duplicate(rows []Row) string {
	seen := map[string]bool{}

	for _, r := range rows {
		for _, v := range r.Vars {
			if seen[v] {
				return v
			}

			seen[v] = true
		}
	}

	return ""
}

// Replace puts the table between a README's markers.
func Replace(readme string, rows []Row) (string, error) {
	head, rest, ok := strings.Cut(readme, Begin)
	if !ok {
		return "", fmt.Errorf("%w: no %s marker", ErrTable, Begin)
	}

	_, tail, ok := strings.Cut(rest, End)
	if !ok {
		return "", fmt.Errorf("%w: no %s marker", ErrTable, End)
	}

	return head + Begin + "\n" + Table(rows) + End + tail, nil
}

// Check says how a README's table differs from the rows': a missing
// marker, a variable set twice, or the first row that differs.
func Check(readme string, rows []Row) error {
	if v := Duplicate(rows); v != "" {
		return fmt.Errorf("%w: %s is set by two values", ErrTable, v)
	}

	want, err := Replace(readme, rows)
	if err != nil {
		return err
	}

	if want == readme {
		return nil
	}

	_, got, _ := strings.Cut(readme, Begin)
	got, _, _ = strings.Cut(got, End)
	have := strings.Split(strings.Trim(got, "\n"), "\n")
	need := strings.Split(strings.Trim(Table(rows), "\n"), "\n")

	for i := range max(len(have), len(need)) {
		h, n := at(have, i), at(need, i)
		if h != n {
			return fmt.Errorf("%w: row %d is %q, the descriptor makes %q", ErrTable, i+1, h, n)
		}
	}

	return fmt.Errorf("%w: the space around the table differs", ErrTable)
}

func at(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}

	return "(none)"
}
