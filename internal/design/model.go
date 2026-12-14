// Package design turns the pages model a page-modeler writes from a published spec into a Markdown file (the screen flow and a table
// per page) and a metadata file, and checks the model against the spec. The model is JSON with a fixed key order, so the output is
// byte-for-byte reproducible and safe to commit. The package takes its inputs as parameters; reading the spec and git is the caller's.
package design

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// Model is the screens of one spec: what each page holds and where a person can go from it.
type Model struct {
	Spec  string   `json:"spec"`
	Title string   `json:"title"`
	Start string   `json:"start"` // the page a person meets first
	Pages []Page   `json:"pages"`
	NoUI  []string `json:"noUI,omitempty"` // acceptance criteria with no visible result: they need no page
}

// Page is one screen.
type Page struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Purpose  string    `json:"purpose"` // what the person does here, in a sentence
	ACs      []string  `json:"acs,omitempty"`
	Elements []Element `json:"elements"`
}

// Element types.
const (
	TextField     = "text-field"
	PasswordField = "password-field"
	TextArea      = "textarea"
	Select        = "select"
	Checkbox      = "checkbox"
	Radio         = "radio"
	Button        = "button"
	Link          = "link"
	Message       = "message" // text the person reads: a title, a hint, an error or a confirmation
	List          = "list"
	Table         = "table"
	Image         = "image"
)

// Element is something on a page. Action and Result say what using it does and what follows; To is the page it leads to (a button
// or a link; empty means the person stays on this page).
type Element struct {
	ID     string   `json:"id"`
	Type   string   `json:"type"`
	Label  string   `json:"label"`
	Action string   `json:"action,omitempty"`
	Result string   `json:"result,omitempty"`
	To     string   `json:"to,omitempty"`
	ACs    []string `json:"acs,omitempty"`
}

// Spec is what the model is checked against: the published spec's identity and its acceptance criteria.
type Spec struct {
	ID, Version, Hash string
	ACs               []string // not withdrawn
	Withdrawn         []string
}

// Problem is one finding of Check; Level is "error" or "warn".
type Problem struct{ Level, Msg string }

func (p Problem) String() string { return p.Level + ": " + p.Msg }

// Errors counts the error-level problems.
func Errors(ps []Problem) int {
	n := 0
	for _, p := range ps {
		if p.Level == "error" {
			n++
		}
	}
	return n
}

// Load reads and decodes a model file; unknown fields are an error so a misspelt key is not silently dropped.
func Load(path string) (*Model, []byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var m Model
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.DisallowUnknownFields()
	if err := d.Decode(&m); err != nil {
		return nil, nil, fmt.Errorf("%s: %v", path, err)
	}
	return &m, b, nil
}

var idRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

func validType(t string) bool {
	switch t {
	case TextField, PasswordField, TextArea, Select, Checkbox, Radio, Button, Link, Message, List, Table, Image:
		return true
	}
	return false
}

// Check judges the model: well-formed, every page reachable, every button and link going somewhere sensible, every acceptance
// criterion of the spec accounted for.
func Check(m *Model, sp Spec) []Problem {
	var ps []Problem
	bad := func(f string, a ...any) { ps = append(ps, Problem{"error", fmt.Sprintf(f, a...)}) }
	warn := func(f string, a ...any) { ps = append(ps, Problem{"warn", fmt.Sprintf(f, a...)}) }

	if m.Spec != sp.ID {
		bad("spec is %q, expected %q", m.Spec, sp.ID)
	}
	if strings.TrimSpace(m.Title) == "" {
		bad("title is empty")
	}
	if len(m.Pages) == 0 {
		bad("no pages")
	}
	pages := map[string]*Page{}
	for i := range m.Pages {
		p := &m.Pages[i]
		switch {
		case !idRe.MatchString(p.ID):
			bad("page id %q must be letters, digits and _, starting with a letter", p.ID)
			continue
		case pages[p.ID] != nil:
			bad("page %q is defined twice", p.ID)
			continue
		}
		pages[p.ID] = p
		if strings.TrimSpace(p.Name) == "" {
			bad("page %q has no name", p.ID)
		}
		if strings.TrimSpace(p.Purpose) == "" {
			bad("page %q has no purpose: say in a sentence what the person does here", p.ID)
		}
		if len(p.Elements) == 0 {
			bad("page %q has no elements: list what the person sees and can do", p.ID)
		}
	}
	if pages[m.Start] == nil {
		bad("start is %q, which is not a page", m.Start)
	}
	// elements
	for _, p := range m.Pages {
		seen := map[string]bool{}
		for _, e := range p.Elements {
			where := p.ID + "." + e.ID
			switch {
			case !idRe.MatchString(e.ID):
				bad("element id %q on page %q must be letters, digits and _, starting with a letter", e.ID, p.ID)
				continue
			case seen[e.ID]:
				bad("element %s is defined twice", where)
				continue
			}
			seen[e.ID] = true
			if !validType(e.Type) {
				bad("element %s has type %q: use text-field, password-field, textarea, select, checkbox, radio, button, link, message, list, table or image", where, e.Type)
			}
			if strings.TrimSpace(e.Label) == "" {
				bad("element %s has no label", where)
			}
			if e.Type == Button && (strings.TrimSpace(e.Action) == "" || strings.TrimSpace(e.Result) == "") {
				bad("button %s needs an action (what it does) and a result (what follows)", where)
			}
			if e.Type == Link && e.To == "" {
				bad("link %s has no to: a link leads to a page", where)
			}
			if e.To != "" {
				switch {
				case e.Type != Button && e.Type != Link:
					bad("element %s is a %s: only a button or a link leads to a page", where, e.Type)
				case pages[e.To] == nil:
					bad("element %s leads to %q, which is not a page", where, e.To)
				case e.To == p.ID:
					bad("element %s leads to its own page: leave to out when the person stays", where)
				}
			}
		}
	}
	// every page reachable from the start
	reach := map[string]bool{}
	if pages[m.Start] != nil {
		reach[m.Start] = true
		q := []string{m.Start}
		for len(q) > 0 {
			c := q[0]
			q = q[1:]
			for _, e := range pages[c].Elements {
				if e.To != "" && pages[e.To] != nil && !reach[e.To] {
					reach[e.To] = true
					q = append(q, e.To)
				}
			}
		}
		for _, p := range m.Pages {
			if pages[p.ID] != nil && !reach[p.ID] {
				bad("page %q cannot be reached from the start page", p.ID)
			}
		}
	}
	// traceability: every cited AC exists and is active; every active AC is on a page or in noUI, not both
	active, wd := set(sp.ACs), set(sp.Withdrawn)
	used := map[string]bool{}
	cite := func(where, id string) {
		switch {
		case active[id]:
		case wd[id]:
			bad("%s cites %s, which the spec withdrew", where, id)
		default:
			bad("%s cites %s, which the spec does not define", where, id)
		}
	}
	for _, p := range m.Pages {
		for _, a := range p.ACs {
			cite("page "+p.ID, a)
			used[a] = true
		}
		for _, e := range p.Elements {
			for _, a := range e.ACs {
				cite("element "+p.ID+"."+e.ID, a)
				used[a] = true
			}
		}
	}
	noUI := map[string]bool{}
	for _, a := range m.NoUI {
		cite("noUI", a)
		if used[a] {
			bad("%s is both on a page and in noUI", a)
		}
		noUI[a] = true
	}
	var missing []string
	for _, a := range sp.ACs {
		if !used[a] && !noUI[a] {
			missing = append(missing, a)
		}
	}
	if len(missing) > 0 {
		bad("acceptance criteria not accounted for (put each on the page or element that shows its result, or in noUI): %s", strings.Join(missing, ", "))
	}
	if len(ps) == 0 && len(m.Pages) > 15 {
		warn("%d pages: more than a designer can take in at a glance; consider splitting the feature", len(m.Pages))
	}
	return ps
}

func set(l []string) map[string]bool {
	m := map[string]bool{}
	for _, s := range l {
		m[s] = true
	}
	return m
}
