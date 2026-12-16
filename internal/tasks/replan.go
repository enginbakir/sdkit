package tasks

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/wecii/sdkit/internal/gitx"
)

// replan.go: the spec moved after tasks were already in Jira. The new plan (tasks.json, made over the new approved
// SHA the usual way) is compared with what Jira has; each existing task gets one action, by its state.
//
//	update     same task (same ACs), todo or started: render it again with the new pin, Jira key stays
//	replace    todo, its AC set changed (an AC was withdrawn): the new task takes over, the old one is superseded
//	retire     todo, every AC withdrawn: nothing replaces it
//	follow-up  merged, an AC text changed: the plan task gets a slug, so it is a new task for the difference
//	manual     started and its AC set changed: a person decides (the task is not touched except for a comment)
//	leave      merged and nothing to do (a withdrawn AC of merged work is only noted)

// Existing is a task already in Jira (`sdkit jira list`).
type Existing struct {
	Key, ExternalID, SpecSha, Status, Category, Parent, Summary string
	Group                                                       bool
	ACs                                                         []string
}

// ParseExisting reads the JSON array `sdkit jira list` prints.
func ParseExisting(b []byte) ([]Existing, error) {
	var raw []map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("existing tasks: not a JSON array: %v", err)
	}
	var out []Existing
	for _, m := range raw {
		e := Existing{Key: Str(m["key"]), ExternalID: Str(m["externalId"]), SpecSha: Str(m["specSha"]), Status: Str(m["status"]),
			Category: Str(m["statusCategory"]), Parent: Str(m["parent"]), Summary: Str(m["summary"])}
		e.Group, _ = m["group"].(bool)
		if l, ok := m["acceptanceCriteria"].([]any); ok {
			for _, a := range l {
				e.ACs = append(e.ACs, Str(a))
			}
		}
		if e.Key != "" && e.ExternalID != "" {
			out = append(out, e)
		}
	}
	return out, nil
}

// ACBody is one scenario of a spec as far as a change detector cares: a hash of its text and whether it is withdrawn.
type ACBody struct {
	Hash      string
	Withdrawn bool
}

var reScenarioHead = regexp.MustCompile(`^#{3,6}[ \t]+Scenario:[ \t]*(AC-[A-Za-z0-9_]+(?:-[A-Za-z0-9_]+)*)(.*)$`)

// ACBodies hashes every scenario of a spec text (the lines from its title to the next heading, whitespace collapsed).
func ACBodies(spec string) map[string]ACBody {
	out := map[string]ACBody{}
	cur, wd := "", false
	var buf []string
	flush := func() {
		if cur == "" {
			return
		}
		h := sha256.Sum256([]byte(strings.Join(strings.Fields(strings.Join(buf, " ")), " ")))
		out[cur] = ACBody{hex.EncodeToString(h[:8]), wd}
	}
	for _, l := range strings.Split(strings.ReplaceAll(spec, "\r\n", "\n"), "\n") {
		if m := reScenarioHead.FindStringSubmatch(l); m != nil {
			flush()
			cur, wd, buf = m[1], strings.Contains(strings.ToLower(m[2]), "(withdrawn"), nil
			// the title text counts too, minus the withdrawn marker, so a reworded title is a change
			if !wd {
				buf = append(buf, m[2])
			}
			continue
		}
		if strings.HasPrefix(l, "#") {
			flush()
			cur = ""
			continue
		}
		if cur != "" {
			buf = append(buf, l)
		}
	}
	flush()
	return out
}

// Action is what to do with one existing task.
type Action struct {
	Key        string   `json:"key"`
	ExternalID string   `json:"externalId"`
	Summary    string   `json:"summary,omitempty"`
	State      string   `json:"state"` // todo | started | merged
	Do         string   `json:"do"`    // update | replace | retire | follow-up | manual | leave
	Changed    []string `json:"changed,omitempty"`
	Withdrawn  []string `json:"withdrawn,omitempty"`
	By         []string `json:"by,omitempty"` // refs of the plan tasks that take over
	Note       string   `json:"note,omitempty"`
	Comment    string   `json:"comment,omitempty"` // text for `sdkit jira comment`, when a person should be told
}

// PlanTask is what to do with one task of the new plan that has no live twin in Jira.
type PlanTask struct {
	Ref  string `json:"ref"`
	Do   string `json:"do"` // create | skip | follow-up
	Note string `json:"note,omitempty"`
	Slug string `json:"slug,omitempty"` // set on a follow-up, so its externalId differs from the merged task's
}

// Replan is the whole result.
type Replan struct {
	Existing []Action          `json:"existing"`
	New      []PlanTask        `json:"new"`
	Keys     map[string]string `json:"keys"`    // externalId -> Jira key for every plan task that already exists (or is covered by merged work), the --keys of render
	Done     []map[string]any  `json:"results"` // result lines for plan tasks that need no Jira write (unchanged, skipped), so `report` counts them
}

// ReplanIn is what Compute needs, already read from outside.
type ReplanIn struct {
	Plan    *Doc                               // the new plan, keys computed
	Have    []Existing                         // Jira
	Merged  map[string]string                  // key -> where the code is merged (git evidence), besides Jira's own done
	At      func(sha string) map[string]ACBody // scenarios of the spec at a SHA
	Version string                             // spec version at the new SHA
	Lang    string
}

func stateOf(e Existing, kids []Existing, merged map[string]string) string {
	own := func(x Existing) string {
		if _, ok := merged[x.Key]; ok || x.Category == "done" {
			return "merged"
		}
		if x.Category == "new" {
			return "todo"
		}
		return "started"
	}
	if !e.Group || len(kids) == 0 {
		return own(e)
	}
	all, none := true, true
	for _, k := range kids {
		s := own(k)
		all = all && s == "merged"
		none = none && s == "todo"
	}
	switch {
	case all:
		return "merged"
	case none:
		return "todo"
	}
	return "started"
}

func short7(s string) string {
	if len(s) > 7 {
		return s[:7]
	}
	return s
}

// Compute decides every action. It is pure: Jira, git and the spec are read by the caller.
func Compute(in ReplanIn) Replan {
	d, newSha := in.Plan, in.Plan.SpecSha
	cur := in.At(newSha)
	tr := strings.HasPrefix(strings.ToLower(in.Lang), "tr")
	say := func(trText, enText string) string {
		if tr {
			return trText
		}
		return enText
	}
	byExt := map[string]int{}
	for i, t := range d.Tasks {
		byExt[t.ExternalID] = i
	}
	kids := map[string][]Existing{}
	for _, e := range in.Have {
		kids[e.Parent] = append(kids[e.Parent], e)
	}
	haveExt := map[string]bool{}
	for _, e := range in.Have {
		haveExt[e.ExternalID] = true
	}
	res := Replan{New: []PlanTask{}, Keys: map[string]string{}, Done: []map[string]any{}}
	doneAC := map[string]string{} // AC -> key of the merged task that already did it, text unchanged
	slugs := map[int]string{}
	var acts []Action
	for _, e := range in.Have {
		st := stateOf(e, kids[e.Key], in.Merged)
		old := in.At(e.SpecSha)
		var changed, withdrawn []string
		for _, ac := range e.ACs {
			n, ok := cur[ac]
			o, hadOld := old[ac]
			switch {
			case !ok || n.Withdrawn:
				if !(hadOld && o.Withdrawn) {
					withdrawn = append(withdrawn, ac)
				}
			case !hadOld || o.Hash != n.Hash:
				changed = append(changed, ac)
			}
		}
		a := Action{Key: e.Key, ExternalID: e.ExternalID, Summary: e.Summary, State: st, Changed: changed, Withdrawn: withdrawn}
		if !e.Group && st == "merged" && len(changed)+len(withdrawn) == 0 {
			for _, ac := range e.ACs {
				doneAC[ac] = e.Key
			}
		}
		pi, inPlan := byExt[e.ExternalID]
		switch {
		case inPlan && st == "merged":
			if len(changed) > 0 {
				a.Do = "follow-up"
				slugs[pi] = "rev-" + short7(newSha)
				a.By = []string{d.Tasks[pi].Ref}
				a.Note = say("merge edilmiş; değişen AC için yeni görev açılır, eskisine dokunulmaz", "merged; the changed ACs get a new task, this one is not touched")
			} else {
				a.Do = "leave"
				res.Keys[e.ExternalID] = e.Key
				res.Done = append(res.Done, map[string]any{"externalId": e.ExternalID, "key": e.Key, "action": "unchanged"})
			}
		case inPlan:
			a.Do = "update"
			res.Keys[e.ExternalID] = e.Key
			if len(changed) > 0 && st == "started" {
				a.Comment = say(
					fmt.Sprintf("Spec değişti (%s v%s, %s): %s güncellendi. Görev yerinde güncellendi; sürüyorsa `sdkit sdd revalidate --sha %s` ile yeni sürüme geçin, merge edilmiş kısmı tekrar yapmayın, yalnızca farkı tamamlayın.", d.SpecID, in.Version, short7(newSha), strings.Join(changed, ", "), newSha),
					fmt.Sprintf("The spec changed (%s v%s, %s): %s updated. This task was updated in place; if you are working on it, move to the new revision with `sdkit sdd revalidate --sha %s`, do not redo what is merged, only finish the difference.", d.SpecID, in.Version, short7(newSha), strings.Join(changed, ", "), newSha))
			}
		default: // its AC set is not in the plan any more
			var by []string
			for _, t := range d.Tasks {
				if haveExt[t.ExternalID] || t.Ref == "" {
					continue
				}
				for _, ac := range t.ACs {
					if contains(e.ACs, ac) {
						by = append(by, t.Ref)
						break
					}
				}
			}
			a.By = by
			switch {
			case st == "merged":
				a.Do = "leave"
				if len(changed) > 0 && len(by) > 0 {
					a.Note = say("merge edilmiş; değişen AC'ler yeni görevde sürer, eskisine dokunulmaz", "merged; the changed ACs continue in the new task, this one is not touched")
				}
				if len(withdrawn) > 0 {
					a.Note = say("merge edilmiş kodda geri çekilen AC'nin davranışı kalmış olabilir: gerekirse temizlik görevi elle açılır", "the behaviour of a withdrawn AC may remain in merged code: open a cleanup task by hand if needed")
				}
			case st == "todo" && len(by) > 0:
				a.Do = "replace"
			case st == "todo":
				a.Do = "retire"
			default:
				a.Do = "manual"
				a.Note = say("sürüyor ve AC kümesi değişti: geliştirici ve analist karar verir; görev otomatik kapatılmaz", "in progress and its AC set changed: the developer and the analyst decide; the task is not closed automatically")
				a.Comment = say(
					fmt.Sprintf("Spec değişti (%s v%s, %s): geri çekilen AC: %s, değişen: %s. Bu görev otomatik kapatılmadı; geri çekilen AC'nin kodunu bırakın ve yeni sürüme `sdkit sdd revalidate --sha %s` ile geçin.", d.SpecID, in.Version, short7(newSha), orDash(withdrawn), orDash(changed), newSha),
					fmt.Sprintf("The spec changed (%s v%s, %s): withdrawn ACs: %s, changed: %s. This task was not closed; drop the code of the withdrawn ACs and move to the new revision with `sdkit sdd revalidate --sha %s`.", d.SpecID, in.Version, short7(newSha), orDash(withdrawn), orDash(changed), newSha))
			}
		}
		acts = append(acts, a)
	}
	res.Existing = acts
	skipKey := map[string]string{}              // plan ref -> key of the merged task that covers it
	covering := func(t Task) (string, string) { // all ACs merged already: the note and the key of the first
		var covered []string
		for _, ac := range t.ACs {
			if k, ok := doneAC[ac]; ok {
				covered = append(covered, ac+" ("+k+")")
			}
		}
		if len(covered) == len(t.ACs) && len(t.ACs) > 0 {
			return strings.Join(covered, ", "), doneAC[t.ACs[0]]
		}
		return strings.Join(covered, ", "), ""
	}
	for _, t := range d.Tasks { // leaves first
		if _, isSlug := slugs[indexOf(d, t.Ref)]; isSlug || haveExt[t.ExternalID] || isGroupRef(d, t) {
			continue
		}
		if _, k := covering(t); k != "" {
			skipKey[t.Ref] = k
		}
	}
	for _, t := range d.Tasks { // a group whose subtasks are all skipped has nothing left to do either
		if !isGroupRef(d, t) || haveExt[t.ExternalID] {
			continue
		}
		all := true
		for _, c := range d.Tasks {
			if c.Of == t.Ref {
				if _, ok := skipKey[c.Ref]; !ok {
					all = false
				}
			}
		}
		if all {
			for _, c := range d.Tasks {
				if c.Of == t.Ref {
					skipKey[t.Ref] = skipKey[c.Ref]
					break
				}
			}
		}
	}
	for i, t := range d.Tasks {
		if s, ok := slugs[i]; ok {
			res.New = append(res.New, PlanTask{Ref: t.Ref, Do: "follow-up", Slug: s})
			continue
		}
		if haveExt[t.ExternalID] {
			continue
		}
		pt := PlanTask{Ref: t.Ref, Do: "create"}
		if k, ok := skipKey[t.Ref]; ok {
			pt.Do, pt.Note = "skip", say("zaten merge edilmiş: ", "already merged: ")+k
			res.Keys[t.ExternalID] = k
			res.Done = append(res.Done, map[string]any{"externalId": t.ExternalID, "key": k, "action": "skipped"})
		} else if !isGroupRef(d, t) {
			if note, _ := covering(t); note != "" {
				pt.Note = say("kısmen merge edilmiş: ", "partly merged already: ") + note
			}
		}
		res.New = append(res.New, pt)
	}
	return res
}

func indexOf(d *Doc, ref string) int {
	for i, t := range d.Tasks {
		if t.Ref == ref {
			return i
		}
	}
	return -1
}

func isGroupRef(d *Doc, t Task) bool {
	for _, x := range d.Tasks {
		if x.Of == t.Ref {
			return true
		}
	}
	return false
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func orDash(l []string) string {
	if len(l) == 0 {
		return "-"
	}
	return strings.Join(l, ", ")
}

// Text is the table for a person.
func (rp Replan) Text() string {
	var b strings.Builder
	sort.SliceStable(rp.Existing, func(i, j int) bool { return rp.Existing[i].Key < rp.Existing[j].Key })
	b.WriteString("existing:\n")
	for _, a := range rp.Existing {
		fmt.Fprintf(&b, "  %-10s %-8s %-10s", a.Key, a.State, a.Do)
		if len(a.Changed) > 0 {
			b.WriteString(" changed: " + strings.Join(a.Changed, ","))
		}
		if len(a.Withdrawn) > 0 {
			b.WriteString(" withdrawn: " + strings.Join(a.Withdrawn, ","))
		}
		if len(a.By) > 0 {
			b.WriteString(" by: " + strings.Join(a.By, ","))
		}
		if a.Note != "" {
			b.WriteString(" | " + a.Note)
		}
		b.WriteString("\n")
	}
	b.WriteString("new plan:\n")
	for _, p := range rp.New {
		fmt.Fprintf(&b, "  %-14s %-10s", p.Ref, p.Do)
		if p.Slug != "" {
			b.WriteString(" slug: " + p.Slug)
		}
		if p.Note != "" {
			b.WriteString(" | " + p.Note)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// replan is `replan <tasks.json> --parent KEY | --existing FILE [--merged KEY,KEY] [--code-repo DIR --base BRANCH] [--out FILE] [--json]`.
func (r *runner) replan(rest []string) int {
	usageMsg := "tasks: usage: replan <tasks.json> (--parent KEY | --existing FILE) [--merged KEY,KEY] [--code-repo DIR --base BRANCH] [--out FILE] [--map FILE] [--results FILE] [--json]"
	parent, exFile, repo, base, out, mapOut, resOut := "", "", "", "", "", "", ""
	var mergedKeys []string
	asJSON := false
	for i := 0; i < len(rest); i++ {
		val := func() string {
			if i+1 < len(rest) {
				i++
				return rest[i]
			}
			return ""
		}
		switch rest[i] {
		case "--parent":
			parent = val()
		case "--existing":
			exFile = val()
		case "--merged":
			mergedKeys = append(mergedKeys, strings.FieldsFunc(val(), func(c rune) bool { return c == ',' || c == ' ' })...)
		case "--code-repo":
			repo = val()
		case "--base":
			base = val()
		case "--out":
			out = val()
		case "--map":
			mapOut = val()
		case "--results":
			resOut = val()
		case "--json":
			asJSON = true
		default:
			fmt.Fprintln(r.Err, usageMsg)
			return exitUsage
		}
	}
	if (parent == "") == (exFile == "") || (repo == "") != (base == "") {
		fmt.Fprintln(r.Err, usageMsg)
		return exitUsage
	}
	if err := r.doc.Keys(); err != nil {
		fmt.Fprintln(r.Err, err)
		return exitFail
	}
	var raw []byte
	if exFile != "" {
		b, err := os.ReadFile(exFile)
		if err != nil {
			fmt.Fprintf(r.Err, "tasks: no such file: %s\n", exFile)
			return exitUsage
		}
		raw = b
	} else {
		if r.Existing == nil {
			fmt.Fprintln(r.Err, "tasks: cannot list Jira here: pass --existing FILE (the output of sdkit jira list)")
			return exitUsage
		}
		s, ok := r.Existing(parent)
		if !ok {
			fmt.Fprint(r.Err, s)
			fmt.Fprintln(r.Err, "tasks: sdkit jira list failed")
			return exitFail
		}
		raw = []byte(s)
	}
	have, err := ParseExisting(raw)
	if err != nil {
		fmt.Fprintln(r.Err, "tasks: "+err.Error())
		return exitFail
	}
	merged := map[string]string{}
	for _, k := range mergedKeys {
		merged[k] = "told"
	}
	if repo != "" {
		for _, e := range have {
			if _, ok := merged[e.Key]; !ok && inBase(repo, base, e.Key) {
				merged[e.Key] = base
			}
		}
	}
	cache := map[string]map[string]ACBody{}
	at := func(sha string) map[string]ACBody {
		if m, ok := cache[sha]; ok {
			return m
		}
		cache[sha] = ACBodies(r.specAt(sha))
		return cache[sha]
	}
	rp := Compute(ReplanIn{Plan: r.doc, Have: have, Merged: merged, At: at, Version: r.specText().Version, Lang: r.Lang})
	for _, a := range rp.Existing { // a candidate found in git while Jira still says open: tell the person, it changes what happens
		if merged[a.Key] == base && base != "" {
			fmt.Fprintf(r.Err, "tasks: replan: %s looks merged into %s (its key is in the history) though Jira says %s: confirm, or leave the key out of the history check\n", a.Key, base, statusOf(have, a.Key))
		}
	}
	if out != "" { // the plan with the slugs of the follow-ups set
		for _, p := range rp.New {
			if p.Slug != "" {
				for i := range r.doc.Tasks {
					if r.doc.Tasks[i].Ref == p.Ref {
						r.doc.Tasks[i].Slug = p.Slug
					}
				}
			}
		}
		if err := os.WriteFile(out, []byte(r.doc.PlanJSON()+"\n"), 0o644); err != nil {
			fmt.Fprintf(r.Err, "tasks: cannot write %s\n", out)
			return exitFail
		}
	}
	if mapOut != "" { // what `render --keys` reads
		b, _ := json.MarshalIndent(rp.Keys, "", "  ")
		if err := os.WriteFile(mapOut, append(b, '\n'), 0o644); err != nil {
			fmt.Fprintf(r.Err, "tasks: cannot write %s\n", mapOut)
			return exitFail
		}
	}
	if resOut != "" { // what `report` reads; the upserts append to it
		var buf bytes.Buffer
		for _, m := range rp.Done {
			b, _ := json.Marshal(m)
			buf.Write(append(b, '\n'))
		}
		if err := os.WriteFile(resOut, buf.Bytes(), 0o644); err != nil {
			fmt.Fprintf(r.Err, "tasks: cannot write %s\n", resOut)
			return exitFail
		}
	}
	if asJSON {
		b, _ := json.MarshalIndent(rp, "", "  ")
		fmt.Fprintln(r.Out, string(b))
	} else {
		fmt.Fprint(r.Out, rp.Text())
	}
	return 0
}

func statusOf(have []Existing, key string) string {
	for _, e := range have {
		if e.Key == key {
			return e.Status
		}
	}
	return "?"
}

// inBase: the key appears in the message of a commit of base (a merge commit or a squashed PR). Developers put the Jira key in
// the PR title; a branch name alone is not looked at, since a branch can exist without being merged.
func inBase(repo, base, key string) bool {
	for _, b := range []string{base, "origin/" + base} {
		if gitx.RevParse(repo, b) == "" {
			continue
		}
		out, err := gitx.Run(repo, "log", b, "-n1", "--format=%h", "-E", "--grep=(^|[^A-Za-z0-9])"+regexp.QuoteMeta(key)+"([^0-9]|$)")
		return err == nil && strings.TrimSpace(out) != ""
	}
	return false
}

// specAt is the markdown of the spec directory at a SHA, without the change records.
func (r *runner) specAt(sha string) string {
	out, _ := gitx.Run(r.Repo, "ls-tree", "-r", "--name-only", sha, "--", r.dir())
	var parts []string
	for _, f := range gitx.Lines(out) {
		if strings.Contains(f, "/changes/") || !strings.HasSuffix(f, ".md") {
			continue
		}
		t, _ := gitx.Run(r.Repo, "show", sha+":"+f)
		parts = append(parts, t)
	}
	return strings.Join(parts, "\n")
}
