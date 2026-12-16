package tasks

import "testing"

const specOld = "#### Scenario: AC-l-1 Giriş\n- **THEN** ok\n#### Scenario: AC-l-2 Hata\n- **THEN** mesaj\n#### Scenario: AC-l-3 Çıkış\n- **THEN** bitir\n"
const specNew = "#### Scenario: AC-l-1 Giriş\n- **THEN**  ok\n#### Scenario: AC-l-2 Hata\n- **THEN** başka mesaj\n#### Scenario: AC-l-3 (withdrawn)\n"

func TestReplan(t *testing.T) {
	sha1, sha2 := "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	plan := func(js string) *Doc {
		d, err := Parse([]byte(js))
		if err != nil {
			t.Fatal(err)
		}
		if err := d.Keys(); err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := plan(`{"specId":"l","specVersion":"1.1","specSha":"` + sha2 + `","tasks":[
 {"ref":"A","acceptanceCriteria":["AC-l-1"]},{"ref":"B","acceptanceCriteria":["AC-l-2"]},{"ref":"C","acceptanceCriteria":["AC-l-1","AC-l-2"]},{"ref":"N","acceptanceCriteria":["AC-l-1"],"slug":"x"}]}`)
	ext := func(ref string) string {
		for _, x := range d.Tasks {
			if x.Ref == ref {
				return x.ExternalID
			}
		}
		return ""
	}
	at := func(sha string) map[string]ACBody {
		if sha == sha1 {
			return ACBodies(specOld)
		}
		return ACBodies(specNew)
	}
	ex := func(key, ref, cat string, acs ...string) Existing {
		return Existing{Key: key, ExternalID: ext(ref), SpecSha: sha1, Category: cat, Status: cat, ACs: acs}
	}
	rp := Compute(ReplanIn{Plan: d, At: at, Lang: "en", Version: "1.1", Merged: map[string]string{"P-5": "feat"},
		Have: []Existing{
			ex("P-1", "A", "new", "AC-l-1"),           // unchanged, todo: update
			ex("P-2", "B", "indeterminate", "AC-l-2"), // text changed, started: update + comment
			ex("P-3", "B", "done", "AC-l-2"),          // text changed, merged: follow-up
			{Key: "P-4", ExternalID: "l:gone", SpecSha: sha1, Category: "new", ACs: []string{"AC-l-3"}},                      // all withdrawn, todo: retire
			{Key: "P-5", ExternalID: "l:gone2", SpecSha: sha1, Category: "indeterminate", ACs: []string{"AC-l-1", "AC-l-3"}}, // merged in git: leave
			{Key: "P-6", ExternalID: "l:gone3", SpecSha: sha1, Category: "indeterminate", ACs: []string{"AC-l-2", "AC-l-3"}}, // started, set changed: manual
			{Key: "P-7", ExternalID: "l:gone4", SpecSha: sha1, Category: "new", ACs: []string{"AC-l-1", "AC-l-3"}},           // todo, partly withdrawn, AC-l-1 is in plan: replace
		}})
	want := map[string]string{"P-1": "update", "P-2": "update", "P-3": "follow-up", "P-4": "retire", "P-5": "leave", "P-6": "manual", "P-7": "replace"}
	for _, a := range rp.Existing {
		if want[a.Key] != a.Do {
			t.Errorf("%s: want %s, got %s (%+v)", a.Key, want[a.Key], a.Do, a)
		}
		if a.Key == "P-2" && a.Comment == "" {
			t.Error("a started task whose AC text changed must be told")
		}
		if a.Key == "P-1" && a.Comment != "" {
			t.Error("an unchanged task is not commented")
		}
	}
	for _, p := range rp.New {
		if p.Ref == "B" && p.Do != "follow-up" {
			t.Errorf("B maps to merged P-3 with a changed AC, so it needs a slug: %+v", p)
		}
	}
}

func TestACBodiesIgnoresSpacing(t *testing.T) {
	a, b := ACBodies(specOld), ACBodies(specNew)
	if a["AC-l-1"] != b["AC-l-1"] || a["AC-l-2"] == b["AC-l-2"] || !b["AC-l-3"].Withdrawn {
		t.Errorf("%v %v", a, b)
	}
}

// Work that is merged already is not planned again, and a task that needs no write still reaches the report and the dependency map.
func TestReplanSkipsMergedAndSeedsKeys(t *testing.T) {
	sha1, sha2 := "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	d, _ := Parse([]byte(`{"specId":"l","specVersion":"1.1","specSha":"` + sha2 + `","tasks":[
 {"ref":"G","acceptanceCriteria":["AC-l-1"]},{"ref":"S","of":"G","area":"backend","acceptanceCriteria":["AC-l-1"]},
 {"ref":"U","acceptanceCriteria":["AC-l-2"]}]}`))
	_ = d.Keys()
	ext := map[string]string{}
	for _, x := range d.Tasks {
		ext[x.Ref] = x.ExternalID
	}
	at := func(string) map[string]ACBody { return ACBodies(specOld) }
	rp := Compute(ReplanIn{Plan: d, At: at, Lang: "en", Version: "1.1", Have: []Existing{
		{Key: "P-1", ExternalID: "l:regrouped", SpecSha: sha1, Category: "done", ACs: []string{"AC-l-1"}}, // merged under another shape
		{Key: "P-2", ExternalID: ext["U"], SpecSha: sha1, Category: "done", ACs: []string{"AC-l-2"}},      // merged, same shape
	}})
	do := map[string]string{}
	for _, p := range rp.New {
		do[p.Ref] = p.Do
	}
	if do["S"] != "skip" || do["G"] != "skip" {
		t.Errorf("a subtask and its group whose ACs are all merged are skipped: %v", do)
	}
	if rp.Keys[ext["S"]] != "P-1" || rp.Keys[ext["U"]] != "P-2" {
		t.Errorf("render needs the keys of what is not written: %v", rp.Keys)
	}
	if len(rp.Done) != 3 { // G, S skipped and U unchanged
		t.Errorf("each of them needs a result line for the report: %v", rp.Done)
	}
}
