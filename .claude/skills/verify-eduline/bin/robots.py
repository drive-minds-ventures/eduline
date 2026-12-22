#!/usr/bin/env python3
"""Runs our copies of Bitrix24's robots (backend/internal/modules/crm/robots_*.go) on this private run, and shows what
they did. Needs `eduline-verify up --robots`.

  robots.py list                          every pipeline: its switch, and the stages whose robots run here
  robots.py switch PIPELINE|all MODE      off, preview or on, as in Settings → Automation (PIPELINE is like 1042-19)
  robots.py enter ET ID STAGE [JSON]      staff move a record to a stage, the robots sweep, and what they did
  robots.py sweep [--skip-pauses]         sweep now, not in up to 5 minutes; --skip-pauses first ends every pause
  robots.py show ET ID                    a record's robot steps, to-dos and e-mails so far
  robots.py stages PIPELINE|all           enters every stage of a pipeline with one demo record; fails on a failed step

Run it through `eduline-verify robots …`, which sets the environment. Only the sweep's clock is changed in the
database (this run's own); everything else goes through the dashboard's routes.
"""
import json, os, subprocess, sys, time

from journey import ApiError, call, event, move_filled, record, sign_in_staff, staff

AUTOMATION = "/admin/v1/crm/automation"


def sql(query):
    """Rows as JSON, from this run's database."""
    # docker directly, not the bash helper: Windows can't run a bash script as a program.
    out = subprocess.run(["docker", "exec", "-i", os.environ["EDULINE_DB_CONTAINER"], "psql", "-U", "eduline", "-d", os.environ["EDULINE_DB"],
                          "-qAt", "-v", "ON_ERROR_STOP=1", "-c", query], capture_output=True, text=True, encoding="utf-8")
    if out.returncode:
        sys.exit(out.stderr)
    return [json.loads(line) for line in out.stdout.splitlines() if line.startswith("{")]


def pipelines():
    page = call("GET", AUTOMATION, opener=staff)
    if page["engine"] != "all":
        sys.exit("the robots are off in this run: start it with `eduline-verify up --robots`")
    return page["pipelines"]


def chosen(name):
    found = [p for p in pipelines() if name in ("all", p["pipeline"])]
    return found or sys.exit(f"no pipeline {name}: see `robots list`")


def wait_for(kind, what, seconds=60):
    for _ in range(seconds * 4):
        if not sql(f"select json_build_object('id', id) from app.jobs where kind = '{kind}' and done_at is null and run_at <= now()"):
            return
        time.sleep(0.25)
    sys.exit(f"{what} did not finish in {seconds} s: `eduline-verify logs api`")


def sweep(skip_pauses=False):
    if skip_pauses:
        sql("update app.crm_bizproc_steps set due_at = now() - interval '1 second' where status = 'waiting'")
    before = sql("select json_build_object('n', count(*)) from app.jobs where kind = 'crm.rules' and done_at is not null")[0]["n"]
    sql("update app.jobs set run_at = now() - interval '1 second' where kind = 'crm.rules' and done_at is null")
    for _ in range(240):
        if sql("select json_build_object('n', count(*)) from app.jobs where kind = 'crm.rules' and done_at is not null")[0]["n"] > before:
            break
        time.sleep(0.25)
    else:
        sys.exit("the sweep did not run in 60 s: `eduline-verify logs api`")
    wait_for("crm.email", "the e-mails")


def done(et, item):
    return {
        "steps": sql(f"""select json_build_object('key', entry_id || step, 'template', template_id, 'step', split_part(step, ':', 2), 'status', status,
            'note', note, 'due', due_at) from app.crm_bizproc_steps where entity_type_id = {et} and item_id = {item} and status <> 'entered' order by at, step"""),
        "todos": sql(f"""select json_build_object('key', id, 'for', bitrix_user_id, 'text', text) from app.staff_todos
            where entity_type_id = {et} and item_id = {item} order by created_at"""),
        "emails": sql(f"""select json_build_object('key', email_key, 'status', status, 'subject', subject) from app.crm_emails
            where deal_id = {item} and email_key like '{"deal" if et == 2 else et}-%' order by created_at"""),
    }


def fresh(now, before):
    seen = {(r["key"], r.get("status")) for rows in before.values() for r in rows}
    return {k: [r for r in rows if (r["key"], r.get("status")) not in seen] for k, rows in now.items()}


def show(got):
    for s in got["steps"]:
        due = f'until {s["due"]}' if s["status"] == "waiting" else ""
        print(f'  {s["status"]:8} {s["template"]}:{s["step"]}  {s["note"][:160].splitlines()[0] if s["note"] else due}')
    for t in got["todos"]:
        print(f'  to-do    for {t["for"]}: {t["text"].splitlines()[0][:110]}')
    for e in got["emails"]:
        print(f'  e-mail   {e["key"]}: {e["status"]}, "{e["subject"]}"')
    if not any(got.values()):
        print("  the robots did nothing")


def enter(moves):
    """Staff make each move (type, record, stage, fields), one sweep runs for all of them, and what the robots did is
    printed. Returns what went wrong."""
    wrong, entered = [], []
    for et, item, stage, given in moves:
        before = done(et, item)
        try:
            if record(et, item)["stageId"] == stage:
                raise ApiError("the record is already at this stage", {})
            entered.append((et, item, stage, before, move_filled(et, item, stage, given)))
        except ApiError as e:
            print(f"{stage}: not driven, {e}")
            wrong.append(f"{stage}: not driven, {e}")
    sweep()
    for et, item, stage, before, asked in entered:
        got = fresh(done(et, item), before)
        print(f'{stage}: record {et}:{item}, now at {record(et, item)["stageId"]}' + (f' (staff filled {", ".join(asked)})' if asked else ""))
        show(got)
        wrong += [f'{stage} {s["step"]}: {s["note"]}' for s in got["steps"] if s["status"] == "failed"]
        wrong += [f'{stage} e-mail {e["key"]}: {e["status"]}' for e in got["emails"] if e["status"] != "sent"]
    sys.stdout.flush()
    return wrong


def stages(name):
    """Every stage of each pipeline, with one demo record of it. The pipelines go side by side, a stage each per sweep."""
    wrong, todo, total = [], [], 0
    for p in chosen(name):
        rows = sql(f"""select json_build_object('id', id) from app.crm_records where entity_type_id = {p["entityTypeId"]} and deleted_at is null
            and fields->>'categoryId' = '{p["categoryId"]}' order by id limit 1""")
        if p["mode"] != "on" or not rows:
            wrong.append(f'{p["pipeline"]}: not driven, {"no demo record" if p["mode"] == "on" else "switched " + p["mode"]}')
            continue
        todo.append((p["entityTypeId"], rows[0]["id"], [s["stage"] for s in p["stages"] if s["runsHere"]]))
    while any(left for _, _, left in todo):
        moves = []
        for et, item, left in todo:
            if left:  # a stage the robots have just moved the record to waits until it has left
                at = record(et, item)["stageId"]
                stage = next((s for s in left if s != at), left[0])
                left.remove(stage)
                moves.append((et, item, stage, None))
        total += len(moves)
        wrong += enter(moves)
    print(f"\n{total} stages")
    return wrong


def report(wrong):
    if wrong:
        sys.exit("Look at:\n" + "\n".join(f"- {w}" for w in wrong))


def main(cmd, args):
    sign_in_staff()
    if cmd == "list" and not args:
        for p in pipelines():
            here = [s["stage"] for s in p["stages"] if s["runsHere"]]
            print(f'{p["pipeline"]:8} {p["mode"]:8} {p["name"]}: {" ".join(here)}')
    elif cmd == "switch" and len(args) == 2 and args[1] in ("off", "preview", "on"):
        for p in chosen(args[0]):
            try:  # the server refuses some (2-1 on: Customer Center deals aren't in our copy)
                call("PUT", f'{AUTOMATION}/{p["pipeline"]}', {"mode": args[1]}, opener=staff)
                print(f'{p["pipeline"]} {args[1]}')
            except ApiError as e:
                if args[0] != "all":
                    raise
                print(f'{p["pipeline"]} refused: {e}')
    elif cmd == "enter" and len(args) in (3, 4):
        pipelines()
        report(enter([(int(args[0]), int(args[1]), args[2], json.loads(args[3]) if len(args) == 4 else None)]))
    elif cmd == "sweep" and args in ([], ["--skip-pauses"]):
        pipelines()
        sweep(bool(args))
        print("swept")
    elif cmd == "show" and len(args) == 2:
        show(done(int(args[0]), int(args[1])))
    elif cmd == "stages" and len(args) == 1:
        report(stages(args[0]))
    else:
        sys.exit(__doc__)


if __name__ == "__main__":
    try:
        main(sys.argv[1] if len(sys.argv) > 1 else "help", sys.argv[2:])
    except ApiError as e:
        sys.exit(f"robots.py: {e}")
