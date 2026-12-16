package lint

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The "Technical impact" section: the questions a spec must answer before tasks are cut from it (does it touch the
// database, the API, events; does it change what exists; what is the risk). Each axis is one line
// `- <axis>: <value> - <reason>`; the value comes from a fixed set so a reader (and generate-tasks) can rely on it.
var impactAxes = []struct {
	Name   string
	Values []string // nil: free text, but not empty
	Risky  []string // values that must cite a decision (D<n>)
}{
	{"data", []string{"none", "additive", "modifies-existing", "destructive"}, []string{"modifies-existing", "destructive"}},
	{"api", []string{"none", "new", "additive", "breaking"}, []string{"breaking"}},
	{"events", []string{"none", "new", "additive", "breaking"}, []string{"breaking"}},
	{"existing", []string{"no", "yes"}, nil}, // yes: names the ACs that change behaviour which already exists
	{"security", nil, nil},
	{"rollout", nil, nil},
}

var (
	reImpactHead = regexp.MustCompile(`(?i)^#{2,3}[ \t]+Technical impact[ \t]*$`)
	reAxisLine   = regexp.MustCompile(`^[ \t]*[-*][ \t]+\**([a-z]+)\**[ \t]*:[ \t]*(.*)$`)
	reDecision   = regexp.MustCompile(`\bD\d+\b`)
)

// checkTechnicalImpact judges the section in a spec directory (published design.md, or the draft's files). A spec made
// before the rule (published, version 1.x or later) gets warnings; a new one gets errors.
func checkTechnicalImpact(files []file, target string) []Problem {
	st, err := os.Stat(target)
	if err != nil || !st.IsDir() {
		return nil
	}
	spec := false
	for _, f := range files {
		if f.rel == "design.md" || f.rel == "prd.md" {
			spec = true
		}
	}
	if !spec {
		return nil
	}
	sev := "error"
	if b, err := os.ReadFile(filepath.Join(target, "spec.meta.json")); err == nil {
		var m struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(b, &m) == nil && m.Version != "" && !strings.HasPrefix(m.Version, "0.") {
			sev = "warn"
		}
	}
	var ps []Problem
	found := false
	for _, f := range files {
		for i, l := range f.lines {
			if !reImpactHead.MatchString(l) {
				continue
			}
			found = true
			ps = append(ps, judgeImpact(f, i+1, sev)...)
		}
	}
	if !found {
		ps = append(ps, Problem{sev, "impact-missing", "design.md", 1,
			"no '## Technical impact' section: answer data, api, events, existing, security and rollout (each `- <axis>: <value> - <reason>`), so the tasks are cut from known technical facts"})
	}
	return ps
}

func judgeImpact(f file, head int, sev string) []Problem {
	got := map[string]string{}
	line := map[string]int{}
	for i := head; i < len(f.lines); i++ {
		l := f.lines[i]
		if strings.HasPrefix(l, "#") {
			break
		}
		if m := reAxisLine.FindStringSubmatch(l); m != nil {
			if _, dup := got[m[1]]; !dup {
				got[m[1]], line[m[1]] = strings.TrimSpace(m[2]), i+1
			}
		}
	}
	var ps []Problem
	add := func(code string, ln int, msg string) { ps = append(ps, Problem{sev, code, f.rel, ln, msg}) }
	for _, ax := range impactAxes {
		raw, ok := got[ax.Name]
		if !ok {
			add("impact-axis", head, "Technical impact has no '"+ax.Name+"' line")
			continue
		}
		val := strings.ToLower(strings.TrimRight(strings.Fields(raw + " ")[0], ".,;:"))
		if raw == "" || val == "unknown" || val == "tbd" || val == "?" {
			add("impact-axis", line[ax.Name], "'"+ax.Name+"' is not answered: write the value, or raise it as an open question (Q<n>) and do not publish yet")
			continue
		}
		if ax.Values != nil && !has(ax.Values, val) {
			add("impact-axis", line[ax.Name], "'"+ax.Name+"' must start with one of: "+strings.Join(ax.Values, ", "))
			continue
		}
		if has(ax.Risky, val) && !reDecision.MatchString(raw) {
			add("impact-decision", line[ax.Name], "'"+ax.Name+": "+val+"' needs the decision that covers it (cite its D<n>)")
		}
		if ax.Name == "existing" && val == "yes" && !acRe.MatchString(raw) {
			add("impact-existing", line[ax.Name], "'existing: yes' must name the ACs that change behaviour which already exists")
		}
	}
	return ps
}

func has(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
