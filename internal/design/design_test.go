package design

import (
	"strings"
	"testing"
)

func okModel() *Model {
	return &Model{Spec: "login", Title: "Login", Start: "login", Pages: []Page{
		{ID: "login", Name: "Login page", Purpose: "The person signs in", ACs: []string{"AC-login-1"}, Elements: []Element{
			{ID: "email", Type: TextField, Label: "E-mail"},
			{ID: "password", Type: PasswordField, Label: "Password"},
			{ID: "submit", Type: Button, Label: "Sign in", Action: "Sends the details", Result: "Home page, or an error above the form", To: "home", ACs: []string{"AC-login-2"}},
			{ID: "forgot", Type: Link, Label: "Forgot password", To: "reset"}}},
		{ID: "home", Name: "Home", Purpose: "The person lands here", Elements: []Element{{ID: "hello", Type: Message, Label: "Welcome"}}},
		{ID: "reset", Name: "Reset", Purpose: "The person asks for a link", Elements: []Element{
			{ID: "send", Type: Button, Label: "Send link", Action: "Sends the link", Result: "A confirmation message", To: "login"}}}},
		NoUI: []string{"AC-login-3"}}
}

var spec = Spec{ID: "login", Version: "0.1", Hash: "h", ACs: []string{"AC-login-1", "AC-login-2", "AC-login-3"}, Withdrawn: []string{"AC-login-4"}}

func TestCheck(t *testing.T) {
	for _, c := range []struct {
		name string
		mut  func(*Model)
		want string // "" = no problem
	}{
		{"valid, with a way back", func(m *Model) {}, ""},
		{"AC not accounted for", func(m *Model) { m.NoUI = nil }, "AC-login-3"},
		{"AC on a page and in noUI", func(m *Model) { m.NoUI = append(m.NoUI, "AC-login-1") }, "both on a page and in noUI"},
		{"AC the spec does not define", func(m *Model) { m.Pages[0].ACs = []string{"AC-login-9"} }, "does not define"},
		{"withdrawn AC cited", func(m *Model) { m.NoUI = append(m.NoUI, "AC-login-4") }, "withdrew"},
		{"button without an action", func(m *Model) { m.Pages[0].Elements[2].Action = "" }, "needs an action"},
		{"button without a result", func(m *Model) { m.Pages[0].Elements[2].Result = "" }, "needs an action"},
		{"link without a destination", func(m *Model) { m.Pages[0].Elements[3].To = "" }, "has no to"},
		{"leads to a page that is not there", func(m *Model) { m.Pages[0].Elements[2].To = "nowhere" }, "not a page"},
		{"leads to its own page", func(m *Model) { m.Pages[0].Elements[2].To = "login" }, "own page"},
		{"a field that leads somewhere", func(m *Model) { m.Pages[0].Elements[0].To = "home" }, "only a button or a link"},
		{"page nobody can reach", func(m *Model) { m.Pages[0].Elements[3].To = "home" }, "cannot be reached"},
		{"start that is not a page", func(m *Model) { m.Start = "zz" }, "not a page"},
		{"page without elements", func(m *Model) { m.Pages[1].Elements = nil }, "no elements"},
		{"page without a purpose", func(m *Model) { m.Pages[1].Purpose = "" }, "no purpose"},
		{"unknown element type", func(m *Model) { m.Pages[0].Elements[0].Type = "input" }, "has type"},
		{"element without a label", func(m *Model) { m.Pages[0].Elements[0].Label = "" }, "no label"},
		{"same element id twice on a page", func(m *Model) { m.Pages[0].Elements[1].ID = "email" }, "defined twice"},
		{"wrong spec", func(m *Model) { m.Spec = "other" }, "expected"},
	} {
		m := okModel()
		c.mut(m)
		got := ""
		for _, p := range Check(m, spec) {
			got += p.String() + "\n"
		}
		if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s: want %q, got:\n%s", c.name, c.want, got)
		}
	}
}

// The Markdown is only pages and what a person does: every transition is an arrow, the start page is marked, there are no actors, and
// the output does not change from one render to the next.
func TestMarkdown(t *testing.T) {
	m := okModel()
	md := string(Markdown(m, "0.1"))
	for _, want := range []string{
		"```mermaid\nflowchart LR",
		`p_login(["Login page"])`,
		`p_login -->|"Sign in"| p_home`,
		`p_login -->|"Forgot password"| p_reset`,
		`p_reset -->|"Send link"| p_login`,
		"| Sign in | button | Sends the details | Home page, or an error above the form | Home | AC-login-2 |",
		"Acceptance criteria with no visible result: AC-login-3.",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in:\n%s", want, md)
		}
	}
	if strings.Contains(strings.ToLower(md), "system") || strings.Contains(strings.ToLower(md), "lane") {
		t.Error("the screen flow shows pages and the person's moves, not a system or a lane")
	}
	if md != string(Markdown(m, "0.1")) {
		t.Error("output is not deterministic")
	}
}
