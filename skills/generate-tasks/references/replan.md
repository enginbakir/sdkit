# Replan: the spec changed after tasks were created

Read at step 1b, when `sdkit jira list <parent>` returned tasks. The spec was revised and is approved at a new SHA; Jira holds the tasks of the old one. Some are done, some in progress, some not started, and some of the code may be merged into the feature branch while Jira still says open.

## 1. Two questions to the analyst (host question tool, one round)

- Where is the feature's code: the repo path and the feature branch the task PRs merge into (`--code-repo <dir> --base <branch>`). "None" is allowed; then only Jira's own Done counts as merged.
- Which Jira keys are merged although Jira does not say Done (`--merged KEY,KEY`). Free text, none is allowed.

## 2. Plan the whole spec at the new SHA

Steps 2, 3a-3d and 4 of `SKILL.md`, over ALL active ACs (`sdkit tasks acs <tasks.json>`, no `--revision`, no `change` field). A task whose AC set is unchanged gets the same `externalId` as the task Jira has, so it is found again. Run `sdkit tasks plan-check` as usual.

## 3. Replan

```
sdkit tasks replan <tasks.json> --parent <KEY> [--code-repo <dir> --base <branch>] [--merged KEY,KEY] \
   --out plan.json --map map.json --results results.jsonl
```

`plan.json` is `tasks.json` with the follow-up slugs set: **from here on use `plan.json`** (re-run `trace` and `cycles` on it). `map.json` holds `externalId -> key` of every plan task that already exists or is covered by merged work (it is `render --keys`, so dependencies resolve). `results.jsonl` already holds the lines of plan tasks that need no write (`unchanged`, `skipped`); the upserts append to it, and `sdkit tasks report` then counts every task.

How "merged" is decided: Jira status category Done; or a key you passed with `--merged`; or the key found in the message of a commit of `--base` (the PR title carries the Jira key). A key found in git while Jira still says open is printed on stderr: show it at the gate, it moves the task from "update" to "follow-up".

What each existing task gets (`--json` for the full record, including the comment text):

| State | AC change | Action |
|---|---|---|
| todo | none or only text | **update**: same Jira key, rendered again with the new pin |
| todo | an AC withdrawn, others stay | **replace**: the new plan task takes over; `sdkit jira supersede <old> --by <new key>` |
| todo | every AC withdrawn | **retire**: `sdkit jira supersede <old> --withdrawn` |
| started | only text | **update**, plus `sdkit jira comment <key> "<comment>"` (the developer runs `sdkit sdd revalidate --sha <new>` and finishes only the difference) |
| started | AC set changed | **manual**: the comment only; the task is not closed or moved |
| merged | none | **leave** |
| merged | text changed | **follow-up**: the plan task gets a slug and becomes a NEW task for the difference; its `summary` names the merged key (write it into `plan.json` before rendering) |
| merged | an AC withdrawn | **leave**, noted: code of a withdrawn behaviour may remain; a cleanup task is the analyst's call |

A plan task whose ACs are all merged already prints `skip` (no task is made; its key in `map.json` is the merged one).

## 4. Plan gate, write, report

Show the analyst the replan table next to the plan-check summary and the AC-to-task table: which tasks change in place, which are replaced or retired, which are follow-ups, which wait for a person, which keys were found merged only in git. No Jira write before the explicit yes.

Then, in `sdkit tasks order` sequence, `render ... --keys map.json --json` and `sdkit jira upsert` for every plan task that replan did not mark `unchanged` or `skipped` (`create`, `update`, `follow-up`, `replace`); append each result to `results.jsonl` and add the new key to `map.json`. Only after all of them exist: the supersedes (each is a dry run first; ask, then `--yes`), then the comments of the in-progress tasks. Then `sdkit tasks report plan.json results.jsonl --out <report.md>`; a task with no result is NOT a success. Rerunning is safe: upserts are idempotent by `externalId`, and replan on the new state finds nothing left to do.
