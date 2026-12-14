package design

import (
	"fmt"
	"strings"
)

func mm(s string) string {
	return strings.NewReplacer("\"", "'", "\n", " ", "<", "&lt;", ">", "&gt;").Replace(s)
}

func cell(s string) string {
	return strings.NewReplacer("|", "\\|", "\n", " ").Replace(strings.TrimSpace(s))
}

// Markdown renders the whole design as one readable file: the way a person moves between the pages (a Mermaid diagram, which GitHub
// draws in the pull request) and, per page, a table of what it holds, what each element does, what follows and where it leads. Only
// pages and what the person does appear: no system steps, no actors. The model must have passed Check.
func Markdown(m *Model, version string) []byte {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }
	name := map[string]string{}
	for _, p := range m.Pages {
		name[p.ID] = p.Name
	}
	w("# %s\n\n", m.Title)
	w("The pages of spec `%s` v%s and the way a person moves between them, written to give the designer a first picture of the work before the real UI design. It is not a UI design. Source: `pages.json`.\n\n", m.Spec, version)
	w("## Screen flow\n\n```mermaid\nflowchart LR\n")
	for _, p := range m.Pages {
		if p.ID == m.Start {
			w("  p_%s([\"%s\"])\n", p.ID, mm(p.Name))
		} else {
			w("  p_%s[\"%s\"]\n", p.ID, mm(p.Name))
		}
	}
	for _, p := range m.Pages {
		for _, e := range p.Elements {
			if e.To != "" {
				w("  p_%s -->|\"%s\"| p_%s\n", p.ID, mm(e.Label), e.To)
			}
		}
	}
	w("```\n\nThe first page is `%s`.\n\n## Pages\n", name[m.Start])
	for _, p := range m.Pages {
		w("\n### %s (`%s`)\n\n%s\n\n", p.Name, p.ID, strings.TrimSpace(p.Purpose))
		if len(p.ACs) > 0 {
			w("AC: %s\n\n", strings.Join(p.ACs, ", "))
		}
		w("| Element | Type | What it does | Result | Goes to | AC |\n|---|---|---|---|---|---|\n")
		for _, e := range p.Elements {
			to := ""
			if e.To != "" {
				to = name[e.To]
			}
			w("| %s | %s | %s | %s | %s | %s |\n", cell(e.Label), e.Type, cell(e.Action), cell(e.Result), cell(to), strings.Join(e.ACs, ", "))
		}
	}
	if len(m.NoUI) > 0 {
		w("\nAcceptance criteria with no visible result: %s.\n", strings.Join(m.NoUI, ", "))
	}
	return []byte(b.String())
}
