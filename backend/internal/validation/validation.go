// Package validation describes mistakes in data that came from the LLM or
// from the marketer.
package validation

import (
	"fmt"
	"strings"
)

// Problem describes one mistake, precisely enough for the LLM or the
// marketer to correct it.
type Problem struct {
	Path    string `json:"path"`
	Message string `json:"message"`
	// Code and Value let the web application explain the problem in its own
	// words. They are empty for mistakes that it does not show.
	Code  string `json:"code,omitempty"`
	Value string `json:"value,omitempty"`
}

// Error contains every problem that was found, not only the first one.
type Error struct {
	Problems []Problem
}

func (e *Error) Error() string {
	lines := make([]string, len(e.Problems))
	for i, problem := range e.Problems {
		lines[i] = problem.Path + ": " + problem.Message
	}
	return "validation failed: " + strings.Join(lines, "; ")
}

// Problems collects mistakes while the data is being checked.
type Problems []Problem

func (p *Problems) Add(path, format string, args ...any) {
	*p = append(*p, Problem{Path: path, Message: fmt.Sprintf(format, args...)})
}

// AddCoded adds a mistake that the web application shows to the marketer.
func (p *Problems) AddCoded(path, code, value, format string, args ...any) {
	*p = append(*p, Problem{Path: path, Code: code, Value: value, Message: fmt.Sprintf(format, args...)})
}

// Err returns nil when nothing was collected, otherwise an *Error.
func (p Problems) Err() error {
	if len(p) == 0 {
		return nil
	}
	return &Error{Problems: p}
}
