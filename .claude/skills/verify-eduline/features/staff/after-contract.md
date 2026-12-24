# After the contract: staff move, the student sees

Staff confirm a contract and move the student's school, visa and travel records (Bitrix24 smart processes) through
their stages. The student's Home and `Үйл явц`, and their parent's, show each stage in plain words, with a push,
the papers to bring and the dates staff filled in. What should happen at each stage: `docs/USER_FLOWS.md`.

## Sub-features

- `ac-confirm` confirming the contract (`C5:WON`, `C7:WON`, `C9:WON`, `C3:WON`) makes the first record and replaces the five steps with the milestones.
- `ac-stage` each stage of each pipeline shows its own step and whose turn it is.
- `ac-handoff` a pipeline's success opens the next one (school → visa → travel → Korea; training level → next level).
- `ac-push` each move sends one push with the step's words. None for the steps marked `quiet` in `backend/internal/modules/crm/spa_steps.go` (`docs/USER_FLOWS.md`, "Which moves send a push"), nor for a record that was only just made: `walk` leaves their Push column empty.
- `ac-papers` the document box gains the record's list (10 lines at the visa step) and loses it when the record closes.
- `ac-dates` a date staff fill in shows under `Чухал огноо` with its school, only while the stage it belongs to is open.
- `ac-parent` the parent sees the same stages (`Хүүхдийн ээлж` instead of `Таны ээлж`).

## How to get to it (user POV)

- Staff: `/admin/search?q=test.<programme>.<n>@example.com`, open the record, move the stage.
- Student: Home (`/`: the hero, `Танаас хүлээгдэж байна`, `Чухал огноо`, `Таны аялал`), `/journey`, `/documents`, `/notifications`.
- Parent: `/guardian`, `/guardian/progress`.

## Driving it with eduline-verify and Chrome

Preconditions:

- Baseline, with the API and Bitrix24's demo portal. `walk` uses the `.5` accounts and can run once per `up`.

- **Every stage.** `$V walk all` (or one programme: `language`, `university-mn`, `university-kr`, `academy`; four at once in parallel take about a minute). It confirms the contract, then moves the record through every stage of every pipeline, filling what the dashboard requires, and prints a table: staff stage, what the student sees, whose turn, papers, push, what staff had to fill. A step in brackets belongs to another record of the same school. `Look at:` lists stages with nothing for the student, or that ask for papers without a list. Known ones: D4 `1.1`, `1.6.1`; D2 Mongolia `1.1`, `1.6.1`; the Korean number pipeline (47). Anything else is new. If a pipeline never gets a record, the walk ends with `NOT COMPLETE`, names it and exits 1: its stages were not checked. The full answers are in `walk-<programme>.json` in the evidence folder.
- **One move.** `$V api GET /v1/applications --as test.university-mn.6@example.com --save before` gives the record in `items` (`1046:1100`). `$V move 1046 1100 DT1046_25:CLIENT` → `moved`. The same `GET` now says `Ярилцлагад орох`, `waitingOn:"you"`, and `GET /v1/notifications` has it on top.
- **New papers.** `$V move 1046 1100 DT1046_25:SUCCESS`. `GET /v1/documents` gains the group `Визийн бичиг баримт` with 10 lines.
- **A date.** `$V move 1046 1100 DT1046_25:CLIENT '{"UF_CRM_11_INTERVIEW_AT":"<in 5 days>T10:30:00+08:00"}'` (from a fresh `up`: the last step closed this record). `GET /v1/key-dates` has `Ярилцлагын огноо, цаг` with `school:"Gachon"`. Move on to `DT1046_25:UC_EP0QW9`: the date is gone.
- **Screen.** Sign in as `test.university-mn.6@example.com`. Home shows `Танаас хүлээгдэж байна` and `Чухал огноо` with `Gachon · <date> · 10:30`. Save `after-contract-home.jpg`.
- **Proof.** The `walk-*.json` files, the before and after `.http.txt` files, the screenshot.

## Gotchas

- The demo portal sends no events itself. `move` and `walk` post the one Bitrix24 would (`/webhooks/bitrix`, token `verify-local`, set only in this copy). A move made on the dashboard's screen changes the app but sends no push here.
- The demo portal sends no event for a record its robots make either, so the CRM copy (`CRM_MIRROR=1`) would find it only at its 15-minute check. `walk` pulls the deal until the record is there (up to 30 s per pipeline). After a `move` that opens the next pipeline, run `$V api POST /admin/v1/crm/record/2/<deal id>/pull --staff dashboard@example.com`; it does nothing within 10 s of the last read.
- With the CRM copy on, a move is saved here first and reaches the portal about a second later. `move` and `walk` wait for that before they post the event; an event posted by hand too early finds the old stage and sends no push.
- Only the robots that make or move records are copied to the demo portal. The e-mails, to-dos and timers of a stage are ours now: drive them with [robots.md](./robots.md).
- Stage moves live in memory and reset when the API restarts.
- A date with no value isn't a bug: check the field is filled, then the stage (`apps/admin/shared/dates.ts`).
- Course levels show in the API and as pushes, but not on the training student's own screens (`docs/USER_FLOWS.md`, gap 3).
