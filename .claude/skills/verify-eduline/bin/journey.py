#!/usr/bin/env python3
"""Drives a student through Bitrix24's stages on the private demo portal and reports what the app shows.

  journey.py move ET ID STAGE [JSON]   one move, as staff make it in the dashboard, then the event Bitrix24 would send
  journey.py walk PROGRAMME|all        test.<programme>.5@example.com from the confirmed contract through every stage
                                       of every pipeline (once per `up`)

Run it through `eduline-verify move|walk`, which set EDULINE_API. It only talks to localhost.
"""
import csv, datetime, http.cookiejar, json, os, sys, time, urllib.error, urllib.parse, urllib.request
from pathlib import Path

API = os.environ["EDULINE_API"]
if urllib.parse.urlsplit(API).hostname != "localhost":
    sys.exit("journey.py: only a local API")
PASSWORD = os.environ["EDULINE_PASSWORD"]
REPO = Path(__file__).resolve().parents[4]
STAGES = REPO / "docs/bitrix-architecture/stages.csv"
FIELDS = json.loads((REPO / "apps/admin/shared/portal.generated.json").read_text())["fields"]
# Programme -> its smart process, its pipelines in the order Bitrix24's robots hand a student on, the deal's stage
# "contract confirmed", and the school or level those robots make the first record from.
PROGRAMMES = {
    "language": (1042, [19, 21, 41, 43, 47], "C5:WON", {"UF_CRM_1787655271": "5501"}),
    "university-mn": (1046, [25, 31], "C7:WON", {"UF_CRM_1785406192": "3701"}),
    "university-kr": (1050, [33, 27, 35], "C9:WON", {"UF_CRM_1785406192": "3701"}),
    "academy": (1038, [15, 29, 49, 51, 53, 55], "C3:WON", {"UF_CRM_1781515601": "691"}),
}
staff = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))


class ApiError(RuntimeError):
    def __init__(self, text, body):
        super().__init__(text)
        self.body = body


def call(method, path, body=None, token=None, opener=None, form=False, multipart=False):
    headers = {"X-Requested-With": "eduline-admin"}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    data = None
    if multipart:
        headers["Content-Type"] = "multipart/form-data; boundary=eduline"
        data = b'--eduline\r\nContent-Disposition: form-data; name="file"; filename="test.pdf"\r\n\r\n%PDF-1.4 test\r\n--eduline--\r\n'
    elif body is not None:
        headers["Content-Type"] = "application/x-www-form-urlencoded" if form else "application/json"
        data = (urllib.parse.urlencode(body) if form else json.dumps(body)).encode()
    req = urllib.request.Request(API + path, data=data, headers=headers, method=method)
    try:
        with (opener or urllib.request.build_opener()).open(req, timeout=30) as r:
            return json.loads(r.read() or b"{}")
    except urllib.error.HTTPError as e:
        raw = e.read().decode()
        try:
            err = json.loads(raw).get("error") or {}
        except ValueError:
            err = {}
        raise ApiError(f"{method} {path}: HTTP {e.code} {raw[:300]}", err) from None


def sign_in_staff():
    call("POST", "/v1/auth/staff/login", {"email": "dashboard@example.com", "password": PASSWORD}, opener=staff)


def sent(et, item, wait=30):
    """Waits until the portal has our change. With the CRM copy on, a move is saved here first and sent a moment later;
    Bitrix24 sends its event only once it has the move. An earlier event finds the old stage and makes no push."""
    end = time.monotonic() + wait
    while changes := record(et, item).get("unsent"):
        if any(c["status"] == "refused" for c in changes) or time.monotonic() > end:
            sys.exit(f"journey.py: the demo portal didn't take the change to {et}:{item}: {changes}")
        time.sleep(0.2)


def event(et, item):
    """What Bitrix24 sends after a change. The demo portal sends nothing itself. The token is this copy's own."""
    sent(et, item)
    call("POST", "/webhooks/bitrix", {"event": "ONCRMDEALUPDATE" if et == 2 else "ONCRMDYNAMICITEMUPDATE", "ts": int(time.time()),
         "data[FIELDS][ID]": item, "data[FIELDS][ENTITY_TYPE_ID]": et, "auth[application_token]": "verify-local"}, form=True)


def move(et, item, stage, fields=None):
    call("POST", f"/admin/v1/crm/record/{et}/{item}/stage", {"stageId": stage, "fields": fields or {}}, opener=staff)
    event(et, item)


def answer(et, code):
    """A made-up answer for a field the stage requires."""
    d = FIELDS[str(et)][code]
    soon = datetime.date.today() + datetime.timedelta(days=5)
    v = {"boolean": "Y", "date": f"{soon}", "datetime": f"{soon}T10:30:00+08:00", "double": 1, "integer": 1, "money": "100000|MNT"}.get(d["type"], "test")
    if d["type"] == "enumeration":
        v = d["items"][0]["id"]
    elif d["type"] == "iblock_element":
        v = str(d["iblockId"] * 100 + 1)
    return [v] if d.get("multiple") else v


def move_filled(et, item, stage, given=None):
    """Moves, filling what the dashboard says is missing. Returns the labels staff would have had to fill."""
    try:
        move(et, item, stage, given)
        return []
    except ApiError as e:
        codes = e.body.get("missing")
        if not codes:
            raise
    fields = dict(given or {})
    for c in codes:
        if FIELDS[str(et)][c]["type"] == "file":  # a paper staff attach (a receipt): its own route
            call("POST", f"/admin/v1/crm/record/{et}/{item}/file/{c}", opener=staff, multipart=True)
        else:
            fields[c] = answer(et, c)
    move(et, item, stage, fields)
    return [FIELDS[str(et)][c]["label"].strip(" ⭐:") for c in codes]


def stage_table():
    with open(STAGES, encoding="utf-8-sig") as f:
        rows = list(csv.reader(f))[1:]
    out = {}
    for et, _, cat, _, sid, name, semantics, *_ in rows:
        if et.isdigit() and cat.isdigit():
            out.setdefault((int(et), int(cat)), []).append((sid, name, semantics))
    return out


class Student:
    def __init__(self, email):
        self.token = call("POST", "/v1/auth/login", {"email": email, "password": PASSWORD})["accessToken"]
        self.seen = {n["id"] for n in self.notes()}

    def get(self, path):
        return call("GET", path, token=self.token)

    def notes(self):
        got = self.get("/v1/notifications")
        return got.get("notifications") or got.get("items") or []

    def new_push(self, wait):
        for _ in range(wait):
            fresh = [n for n in self.notes() if n["id"] not in self.seen]
            if fresh:
                self.seen |= {n["id"] for n in fresh}
                return " / ".join(f'{n["title"]}: {n["body"]}' for n in fresh)
            time.sleep(0.3)
        return ""


def snapshot(s, et, item):
    """What the app shows for this item: its application row, the item's document lines, the dates."""
    key = f"{et}:{item}"
    apps = [a for t in s.get("/v1/applications")["tracks"] for a in t["applications"] if key in a["items"]]
    a = apps[0] if apps else None
    box = s.get("/v1/documents")
    docs = sum(len(g["items"]) for g in box["groups"] if g["id"] == key)
    return {"lead": bool(a) and a["key"] == key, "app": a, "docs": docs, "general": sum(len(g["items"]) for g in box["groups"] if ":" not in g["id"] or g["id"].startswith("school:")),
            "dates": s.get("/v1/key-dates")["dates"]}


def record(et, item):
    return call("GET", f"/admin/v1/crm/record/{et}/{item}", opener=staff)


def items_of(deal, et):
    return [r for r in record(2, deal).get("children") or [] if r["entityTypeId"] == et]


def items_in(deal, et, cat, wait=30):
    """The deal's items in a pipeline. The robots just made them in the portal, and the demo portal, unlike Bitrix24,
    sends no event for a new record, so our CRM copy (CRM_MIRROR=1) would only find it at its 15-minute check. Ask for
    it as the card's "Refresh from Bitrix24" does. The API skips a record it read in the last 10 s, so keep asking."""
    end = time.monotonic() + wait
    while True:
        mine = sorted(r["id"] for r in items_of(deal, et) if r["categoryId"] == cat)
        if mine or time.monotonic() > end:
            return mine
        call("POST", f"/admin/v1/crm/record/2/{deal}/pull", opener=staff)
        time.sleep(1)


def walk(programme):
    """Returns the stages it drove and the pipelines it couldn't, because no record ever appeared there."""
    et, cats, won, first = PROGRAMMES[programme]
    email = f"test.{programme}.5@example.com"
    s = Student(email)
    table = stage_table()
    hits = call("GET", "/admin/v1/crm/search?q=" + urllib.parse.quote(email), opener=staff)
    deal = next(h["id"] for h in hits["rows"] if h["entityTypeId"] == 2)
    lines, gaps, missing = [], [], []
    print(f"\n### {programme}: {email}, deal {deal}\n")
    print("| Bitrix24 stage (staff) | Student sees | Whose turn | Papers on this record | Push | Staff must fill |\n|---|---|---|---|---|---|")
    asked = move_filled(2, deal, won, first) if record(2, deal)["stageId"] != won else []
    print(f"| contract confirmed `{won}` | {', '.join(a['step'] for t in s.get('/v1/applications')['tracks'] for a in t['applications']) or 'nothing'} | | | {s.new_push(10)} | {', '.join(asked)} |")
    for cat in cats:
        mine = items_in(deal, et, cat)
        if not mine:
            print(f"| **pipeline {cat}** | no record here: the robots made none | | | | |")
            missing.append(f"{programme} pipeline {cat}")
            continue
        item = mine[0]
        # Success last: its robot hands the student to the next pipeline.
        order = sorted(table[(et, cat)], key=lambda x: ["process", "failure", "success"].index(x[2]))
        for sid, name, _ in order:
            asked = []
            if record(et, item)["stageId"] == sid:  # the robot just put it here: the event for the new record, no move
                event(et, item)
            else:
                asked = move_filled(et, item, sid)
            push = s.new_push(10)
            got = snapshot(s, et, item)
            a = got["app"]
            step = "—" if not a else a["step"] if got["lead"] else f'({a["step"]})'
            who = "" if not a else a["waitingOn"] or a["outcome"] or ""
            print(f'| {name} `{sid}` | {step} | {who} | {got["docs"] or ""} | {push} | {", ".join(asked)} |', flush=True)
            if et == 1038:  # Сургалт: the student's level is their class in the dashboard, so nothing here reaches the app
                if push:
                    gaps.append(f"{name} ({sid}): a Bitrix24 training level sent a push")
            elif not a:
                gaps.append(f"{name} ({sid}): the student sees nothing")
            elif got["lead"] and a["action"] == "documents" and not got["docs"]:
                gaps.append(f"{name} ({sid}): the app asks for papers, but this record has no list ({got['general']} general lines in the box)")
            lines.append({"stage": sid, "name": name, "push": push, "asked": asked, **got})
    if gaps:
        print("\nLook at:")
        for g in gaps:
            print(f"- {g}")
    return lines, missing


if __name__ == "__main__":
    cmd, *args = sys.argv[1:] or ["help"]
    if cmd == "move" and len(args) in (3, 4):
        sign_in_staff()
        move(int(args[0]), int(args[1]), args[2], json.loads(args[3]) if len(args) == 4 else None)
        print("moved")
    elif cmd == "walk" and len(args) == 1 and (args[0] == "all" or args[0] in PROGRAMMES):
        sign_in_staff()
        missing = []
        for p in PROGRAMMES if args[0] == "all" else [args[0]]:
            result, skipped = walk(p)
            missing += skipped
            if d := os.environ.get("EDULINE_EVIDENCE"):
                Path(d, f"walk-{p}.json").write_text(json.dumps(result, ensure_ascii=False, indent=1))
        if missing:
            sys.exit("\nwalk: NOT COMPLETE. No record appeared, so these stages were not checked: " + ", ".join(missing))
    else:
        sys.exit(__doc__)
