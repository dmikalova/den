package library

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// Franchises maps the start of a title to the franchise it belongs to.
type Franchises []franchise

type franchise struct {
	name     string
	prefixes []string
}

// ParseFranchises reads lines of the form "Franchise: title, title".
func ParseFranchises(r io.Reader) (Franchises, error) {
	var list Franchises
	scanner := bufio.NewScanner(r)
	for n := 1; scanner.Scan(); n++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, titles, ok := strings.Cut(line, ":")
		f := franchise{name: strings.TrimSpace(name)}
		for t := range strings.SplitSeq(titles, ",") {
			if p := normalize(t); p != "" {
				f.prefixes = append(f.prefixes, p)
			}
		}
		if !ok || f.name == "" || len(f.prefixes) == 0 {
			return nil, fmt.Errorf("line %d is not \"Franchise: title, title\": %q", n, line)
		}
		list = append(list, f)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read the franchises: %w", err)
	}
	return list, nil
}

// Of returns the franchise of a title, or "" if the list does not have it.
func (l Franchises) Of(name string) string {
	name = normalize(name) + " "
	for _, f := range l {
		for _, p := range f.prefixes {
			if strings.HasPrefix(name, p+" ") {
				return f.name
			}
		}
	}
	return ""
}
