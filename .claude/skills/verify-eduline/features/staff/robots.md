# Robots: what a stage does by itself

When a record enters a stage, our copies of Bitrix24's robots act on it: they e-mail the student, give staff a to-do,
fill fields, move the record on, or copy it into the next pipeline. Staff switch each pipeline off, to preview or on in
Settings → Automation. The code is `backend/internal/modules/crm/robots_*.go`; what Bitrix24's own robots did is in
`docs/bitrix-architecture/automation-robots.csv`.

## Sub-features

- `rb-switch` a pipeline is off, in preview (writes down what it would do) or on.
- `rb-stage` each stage's robots do their steps once, within 5 minutes of the record entering.
- `rb-email` one e-mail a step, to the student, also when staff made the move on the dashboard.
- `rb-handoff` a pipeline's success makes the next pipeline's record, whose own robots then start.
- `rb-pause` a pause ends on its date and the steps after it run, if the record is still at the stage.
- `rb-student` the student's app shows the stage the robots moved the record to.
- `rb-log` the steps are in the pipeline's log, and to-dos on the person's home page.

## How to get to it (user POV)

- Staff (admin): Тохиргоо → Автомат (`/admin/settings/automation`) for the switches and the log: expand a pipeline's row for its stages and "Сүүлийн алхмууд". Switching one on asks for a browser confirm ("turn its robots off in Bitrix24 today").
- Staff: their to-dos on the home page `/admin/`. One due today is in "Өнөөдөр хийх"; a later one is folded at the bottom under "Роботын сануулга N" (327's is due in 3 days). An admin sees another person's with Тохиргоо → Өөр хүнээр харах: the person, then their team and role (deal 1034's is user 11, Сарнай Д., D4 Монгол · Ажилтан). "Хийсэн гэж тэмдэглэх" ticks it off; `done_by` is the admin signed in.
- Staff: move a record on its page (`/admin/r/<type>/<id>`), as in [after-contract.md](./after-contract.md): switch to "Дэлгэрэнгүй" (top right), then the school's "Өөр шат руу" menu, then confirm. The robots act at the next sweep (`$V robots sweep`); reload the page to see where they moved it.
- Student: Home, `/journey`.

## Driving it with eduline-verify and Chrome

Preconditions:

- `$V up --robots` (add `--admin` for the screens; not `--no-web` for the student's). Doctor shows `robots:` and `S3 on`: many stages need a file (`docker compose up -d s3` before `up`). Every pipeline starts off.
- The records below are the demo's after a fresh `up`. To find others: `$V psql -c "select id, fields->>'stageId' from app.crm_records where entity_type_id = 1042 and fields->>'categoryId' = '21'"`.

- **Every stage.** `$V robots switch all on`, then `$V robots stages all` (about 2.5 minutes, or one pipeline: `stages 1042-21`). One demo record per pipeline enters every stage that has robots; each prints its steps, to-dos and e-mails. It ends with the number of stages (86) and `Look at:` (exit 1). Known there: `2-0` has no demo record, `2-1` is refused when switched on (Customer Center deals aren't in our copy, so Bitrix24 keeps those robots: `switch all on` prints `2-1 refused`) and so is `switched preview` or `off`, and `1046-37` and `2-3` have one stage and their record is already at it. A deal with no consultant (`C5:UC_8O3XVR`, `C7:PREPARATION`) shows `skipped … no responsible person`, as Bitrix24 does nothing then. Anything else is new.
- **The student sees it.** `$V robots switch 1046-25 on`, `$V robots enter 1046 1100 DT1046_25:NEW` → `move → DT1046_25:UC_DGBEVJ`. `$V api GET /v1/applications --as test.university-mn.6@example.com --save robots-student` has `Бичиг баримт бүрдүүлэх`, `waitingOn:"you"` for `1046:1100`.
- **Preview.** `$V robots switch 1042-21 preview`, `$V robots enter 1042 1202 DT1042_21:FAIL` → `would 487:refused-email`.
- **On, once.** `$V robots switch all on`, `$V robots enter 1042 1202 DT1042_21:UC_PPYECO` → `done 511:ticket-email` and `e-mail 1042-511-0: sent`. `$V robots sweep` and `$V robots show 1042 1202`: still one of each.
- **Hand-over.** `$V robots enter 1042 1202 DT1042_21:SUCCESS` → `copy … → pipeline 41`. `$V robots sweep`, `$V robots show 1042 90000000`: the new record's own robots ran (template 531).
- **Pause.** `$V robots enter 2 1034 C5:UC_ACIQ3T` → `waiting … until <in two weeks>`. `$V robots sweep --skip-pauses`, `$V robots show 2 1034` → a to-do.
- **Log.** `$V api GET '/admin/v1/crm/automation/log?pipeline=1042-21' --staff dashboard@example.com --save robots-log`. The e-mails' text: `$V logs api 400 | grep "mail (log driver"`.
- **Proof.** The command's output (`tee` it into `$($V evidence)`), the saved calls, a screenshot of `/admin/settings/automation` with the log open.

The exact steps of every stage, for more kinds of student, are tested in `backend/internal/crmsync/robots_scenarios_test.go`
(a new stage needs a row there); the engine (re-entry, stages passed through, lookups) in `robots_engine_test.go`; the fields, options and
stages the code names in `backend/internal/modules/crm/robots_portal_test.go`. Change a robot: run those, then this recipe.

## Gotchas

- Without `--robots` none of our robots run: only the demo portal's few that make or move records.
- The demo portal's own copy robots stay on, so a hand-over also makes the demo's record. Ours is the one numbered from 90,000,000. `C9:PREPAYMENT_INVOICE` with no fee is moved to won by the demo too, before our robots look.
- In preview the student still gets the e-mail the dashboard itself sends on a move (`CRM_EMAILS`). `would` is only about the robots.
- A robot's own move sends no push here: Bitrix24 sends that event, and the demo portal sends none.
- `sweep` runs the 5-minute job now and `--skip-pauses` ends every pause of the run. They change only the clock (`run_at`, `due_at`). Don't write steps or entries by hand.
- **Leave and come back.** Every stage move is written down (`app.crm_stage_moves`), so a record that leaves a stage and comes back between two sweeps gets its robots again: after `enter 1042 1493 DT1042_21:FAIL`, `$V move 1042 1493 DT1042_21:NEW`, `$V move 1042 1493 DT1042_21:FAIL`, `$V robots sweep`, `show` lists the refusal e-mail (`1042-487-0`) twice and `DT1042_21:NEW`'s (`1042-477-1`) once: a stage passed through between two sweeps runs its robots once, but its pauses and moves show `skipped … the record had moved on`.
- A to-do's text links to `PUBLIC_URL/admin/r/…`, which here is the API (:8090) with no dashboard: open the record on :8084.
- A proof here says nothing about the robots still switched on in the live portal.
