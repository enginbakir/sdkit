---
name: generate-design
description: Analyst environment. Turns a published spec into the list of its pages (what is on each screen, what each element does, where a person goes next) and a simple screen flow, in a Markdown file, that gives the designer a first picture of the screens before the real UI design. Offered at the end of generate-specs when the feature has a user interface; also usable alone on any spec that already exists. Never changes the spec; the result goes in its own PR.
license: MIT
metadata:
  author: spec-driven-kit
  version: "2.0"
---

Makes the list of pages from a spec that already exists: not a UI design, an orientation for the person who will design it. A `page-modeler` role writes a small model (`pages.json`: the pages, their elements, the buttons and links that lead to other pages); `sdkit design` checks it against the spec and renders `process.md` from it (the way between the pages, and a table per page); the analyst corrects; the result joins the spec's open pull request (when this runs right after `generate-specs`, on the branch `spec/<id>`), or has a pull request of its own when the spec is already merged or the design is made alone. The spec, its hash and its review are never touched, so `generate-specs` is never interrupted by this. `<kit>`, how to ask the user and how to start a fresh subagent: `spec-driven-dev/references/hosts.md`. The model format is in `references/pages-model.md`; read it at step 2.

**Two rules that never bend.** (1) Nothing is written under `specs/<id>/`; the design lives in `designs/<id>/`. (2) The pages show what the spec says, and only what a person sees and does: no system lane, no system steps. A page, element or move the spec does not state is a question for the analyst (and, if it is a real gap in the spec, a job for `update-specs`), never something the model quietly adds.

## Language

Everything written for people (questions, page names and purposes, element labels, actions and results, the PR body) is in `ANALYST_LANGUAGE` (`sdkit.env`, default `tr`; `sdkit.local.env` wins). Ids, types, keys and file names stay English.

## When it runs

- **From `generate-specs`.** Its last step asks the analyst whether the feature needs a user interface; on yes it invokes this skill with the spec id.
- **Alone.** Any time, for any `<id>` whose spec exists (on its branch or merged). No spec, no design: step 1 stops and points at `generate-specs`.

## Steps

Print `[sdkit] generate-design - Step <n>/4: <name> - started|done` per step.

1. **Input.** `sdkit design acs <id>` must succeed: it reads `<SPECS_DIR>/<id>/` in the working tree and lists the acceptance criteria the pages have to account for. If it fails, stop and say the spec is missing or on another branch (check out `spec/<id>` or the base branch). If `designs/<id>/` already exists, run `sdkit design check <id>`: a STALE message means the spec changed since; ask whether to rework the pages or leave it. Note the spec version it prints.
2. **Model.** Run the `page-modeler` role in a fresh subagent (`sdkit run-role page-modeler` where the host has none) with the spec directory, the `sdkit design acs` output, `<project-dir>/project.md`, the language and the target `<project-dir>/work/design/<id>/pages.json`. It runs `sdkit design check <id> --model <that file>` itself; run it again and send errors back to the role until it is clean.
3. **Ask, correct.** Show the analyst the pages, what is on each (the elements, what the buttons do and where they lead) and the moves between them in plain text, not the JSON. The role's assumptions and open questions are decisions only a person has: ask them in rounds (host question tool, at most 4 per round, the safest default first and marked), put each answer into the model, re-run the role only for what changed and check again. Never guess. A gap that belongs in the spec itself is reported, not patched here.
4. **Build and hand over.** `sdkit design build <id>` writes `designs/<id>/` (`pages.json`, `process.md`, `design.meta.json`; it removes `process.json` and `process.bpmn` left by an older version of this skill); `sdkit design check <id>` must pass. Tell the analyst where the files are and how to read them: `process.md` shows the way between the pages as a diagram in the pull request, then a table per page. Ask whether to publish. On yes: write the PR body (what this is, spec id and version, "orientation for the designer, not a UI design, not an approval", how to read `process.md`) to a file and run `sdkit design publish <id> --title "docs(design): <id> pages and screen flow" --body-file <file>`. On the spec's own branch (`spec/<id>`, the case right after `generate-specs`) it commits only `designs/<id>/` onto that branch and pushes it, so the design is part of the spec's open pull request and no second PR is made. On any other branch it cuts `design/<id>` from the base branch, commits only `designs/<id>/`, pushes and opens a PR of its own. Never push or open the PR yourself. Report the PR URL, the spec version it was made from and any open questions.

After the spec changes (`update-specs`), `sdkit design check <id>` says STALE: re-run this skill on the new version; the branch is reused (the spec's own, or `design/<id>`).
