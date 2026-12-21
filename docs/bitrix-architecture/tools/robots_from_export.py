#!/usr/bin/env python3
"""Bitrix24's automation robots as rules our app's robot engine runs (backend/internal/modules/crm/bizproc.go).

Usage (from the repo root; the export is the unzipped portal configuration, see AGENTS.md):

    python3 -I docs/bitrix-architecture/tools/robots_from_export.py docs/bitrix-exports

It reads every robot template (BIZPROC_MAIN/*.json: one per stage) and writes one file per pipeline to
backend/internal/modules/crm/data/robots/bizproc/<entity type>-<category>-<name>.json (names in PIPELINES below),
plus README.md there: which file is which pipeline and team, and how to read one. Each template keeps its tree
(conditions, parallel lines, pauses) with only what the engine needs, and says whether our app can run it:

  - "runs": every active step is one the engine does (set fields, move, e-mail, pause, new item, staff to-do,
    responsible person).
  - "stays": it keeps running in Bitrix24, with "why": a step the engine doesn't do yet (a Bitrix24 document, a
    copy of the deal, a webhook…), or steps another switch already does on dashboard moves (contracts, invoices,
    won items).

Nothing secret is written: webhook addresses and e-mail bodies are left out (e-mails are the ones in
crm/data/emails/robots.json, by key). The Сургалт course (SPA 1038) is crm/data/robots/course.json, written by hand.
"""

import csv
import glob
import json
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
OUT = os.path.join(ROOT, 'backend/internal/modules/crm/data/robots/bizproc')
EMAILS = os.path.join(ROOT, 'backend/internal/modules/crm/data/emails/robots.json')
ROBOTS_CSV = os.path.join(ROOT, 'docs/bitrix-architecture/automation-robots.csv')
ENUMS_CSV = os.path.join(ROOT, 'docs/bitrix-architecture/enum-options.csv')
STAGES_CSV = os.path.join(ROOT, 'docs/bitrix-architecture/stages.csv')

# Pipelines whose robots are Go code (backend/internal/modules/crm/robots_*.go): no file is written for them.
CODE = {'1046-31': 'robots_d2mn_visa.go'}

# Each pipeline's file name and what it is, so the files can be told apart later. A pipeline not listed here gets
# "unnamed" and a line in the output: add it.
PIPELINES = {
    '2-0': ('deal-default', 'Deals, Default pipeline: unused (Bitrix24\'s own English demo robots).'),
    '2-1': ('deal-customer-center', 'Deals, C1 CUSTOMER CENTER: every inquiry starts here (Customer Center team).'),
    '2-3': ('deal-academy', 'Deals, C3 СУРГАЛТ: Сургалт (academy) course sales; won → a course item (SPA 1038).'),
    '2-5': ('deal-d4-language', 'Deals, C5 ХЭЛНИЙ БЭЛТГЭЛ: D4 language-course sales (D4 Mongolia team); won → SPA 1042.'),
    '2-7': ('deal-d2-mn', 'Deals, C7 ҮНДСЭН АНГИ (mn): D2 degree sales in Mongolia (D2 Mongolia team); won → SPA 1046.'),
    '2-9': ('deal-d2-kr', 'Deals, C9 ҮНДСЭН АНГИ (kr): D2 degree sales via Seoul (D2 Korea team); won → SPA 1050.'),
    '1042-19': ('d4-1-school', 'SPA 1042 Хэлний бэлтгэл (D4 students), 1. СУРГУУЛЬ: school application and admission.'),
    '1042-21': ('d4-2-visa', 'SPA 1042 Хэлний бэлтгэл, 2. VISA: visa documents and filing.'),
    '1042-41': ('d4-3-going', 'SPA 1042 Хэлний бэлтгэл, 3. СОЛОНГОС ЯВАХ: tickets and departure.'),
    '1042-43': ('d4-4-in-korea', 'SPA 1042 Хэлний бэлтгэл, 4. СОЛОНГОСТ БАЙГАА ОЮУТНУУД: students in Korea.'),
    '1042-47': ('d4-5-phone', 'SPA 1042 Хэлний бэлтгэл, 5. СОЛОНГОС ДУГААР: Korean phone number (KT team).'),
    '1046-25': ('d2mn-1-school', 'SPA 1046 Үндсэн анги (mn, D2 students from Mongolia), 1. СУРГУУЛЬ: applications and admission.'),
    '1046-31': ('d2mn-2-visa', 'SPA 1046 Үндсэн анги (mn), 2. ВИЗ МЭДҮҮЛЭХ: visa filing.'),
    '1046-37': ('d2mn-3-phone', 'SPA 1046 Үндсэн анги (mn), 3. СОЛОНГОС ДУГААР: Korean phone number (KT team).'),
    '1050-27': ('d2kr-2-korea', 'SPA 1050 Үндсэн анги (kr, D2 via Seoul), 2. СОЛОНГОС: the Seoul side of each application.'),
    '1050-33': ('d2kr-1-mongolia', 'SPA 1050 Үндсэн анги (kr), 1. МОНГОЛ: the Mongolia side of each application.'),
    '1050-35': ('d2kr-3-chosen-school', 'SPA 1050 Үндсэн анги (kr), 3. СОНГОСОН СУРГУУЛЬ: the school the student chose.'),
    '1062-59': ('academy-classes', 'SPA 1062 СУРГАЛТЫН АНГИ: academy classes and their seat counts.'),
    '1080-71': ('refunds', 'SPA 1080 Буцаалт, цуцлалт: refund and cancellation requests (manager and accountant to-dos).'),
}

# List options: robots name them by XML_ID, our copy and REST by option id. (entity type, field, xml_id) → id.
XML_IDS = {}

# Templates whose contract, invoice or school-item steps another switch runs on dashboard moves: the whole stage
# stays with Bitrix24's robots (which skip those steps when our app did them).
ELSEWHERE = {
    261: 'CRM_CONTRACTS makes its contract and fee rows', 349: 'CRM_CONTRACTS makes its contract and fee rows',
    413: 'CRM_CONTRACTS makes its contract, fee rows and confirmation link',
    555: 'CRM_CONTRACTS and CRM_INVOICES make its contract, fee rows and invoice',
    263: 'CRM_INVOICES makes its invoice', 351: 'CRM_INVOICES makes its invoice', 479: 'CRM_INVOICES makes its invoice',
    355: 'CRM_WON_ITEMS makes its school items', 415: 'CRM_WON_ITEMS makes its school items',
    255: 'CRM_WON_ITEMS makes its course items', 265: 'CRM_WON_ITEMS makes its course item',
}

UNSUPPORTED = {
    'CrmGenerateEntityDocumentActivity': 'makes a Bitrix24 document',
    'CrmConvertDocumentActivity': 'converts the deal (smart invoice)',
    'WebHookActivity': 'calls a webhook', 'CrmSetContactField': "changes the contact's fields",
    'CrmAddProductRow': 'adds product rows', 'CrmRemoveProductRow': 'removes product rows',
}


def option_id(et, field, v):
    """A list option named by its XML_ID, as its option id; anything else as it is."""
    if isinstance(v, list):
        return [option_id(et, field, x) for x in v]
    if isinstance(v, str):
        return XML_IDS.get((et, field, v), v)
    return v


def item_filter(raw, et):
    """A robot's filter for other items ({"items": [[condition, "AND"|"OR"], ...]}) → groups (OR) of conditions (AND)
    on the other item's fields; values may read the record the robot runs for ({=Document:…})."""
    if isinstance(raw, str):
        raw = json.loads(raw)
    groups = []
    for i, (c, joiner) in enumerate((raw or {}).get('items') or []):
        if i == 0 or str(joiner).upper() == 'OR':
            groups.append([])
        groups[-1].append({'field': c['field'], 'op': c['operator'],
                           'value': option_id(et, c['field'], str(c.get('value') or ''))})
    return groups


def people(v):
    """A robot's "who": a list or one, empty = nobody."""
    if isinstance(v, str):
        v = v.strip()
        if v.startswith('['):
            v = json.loads(v)
    if v in (None, '', [], 'null'):
        return None
    return v


def conds(raw, et):
    """mixedcondition → groups (OR) of conditions (AND). A condition's joiner 1 starts a new group."""
    if isinstance(raw, str):
        raw = json.loads(raw)
    groups = []
    for i, c in enumerate(raw or []):
        if c.get('object') != 'Document':
            raise ValueError('condition on ' + str(c.get('object')))
        if i == 0 or str(c.get('joiner', '0')) == '1':
            groups.append([])
        groups[-1].append({'field': c['field'], 'op': c['operator'],
                           'value': option_id(et, c['field'], str(c.get('value') or ''))})
    return groups


class Template:
    def __init__(self, d, email_keys):
        self.d = d
        self.id = d['ID']
        self.email_keys = email_keys
        self.email_n = 0
        self.why = set()
        t = d['DOCUMENT_TYPE']
        self.et = 2 if t == 'DEAL' else int(t.split('_')[1])

    def prefix(self):
        t = self.d['DOCUMENT_TYPE']
        return 'deal' if t == 'DEAL' else t.split('_')[1]

    def node(self, n):
        """One step, cleaned; None for a step that does nothing."""
        t, p = n['Type'], n.get('Properties') or {}
        if t == 'CrmSendEmailActivity':
            # Numbered over every e-mail step, switched off ones included, as robots.json is.
            key = f'{self.prefix()}-{self.id}-{self.email_n}'
            self.email_n += 1
        if n.get('Activated') == 'N':
            return None
        out = {'id': n['Name'], 'title': (p.get('Title') or '').strip()}
        kids = [k for k in (self.node(c) for c in n.get('Children') or []) if k]
        if t in ('SequentialWorkflowActivity', 'SequenceActivity'):
            return {**out, 'type': 'seq', 'do': kids}
        if t == 'ParallelActivity':
            return {**out, 'type': 'par', 'do': kids}
        if t == 'IfElseActivity':
            return {**out, 'type': 'if', 'branches': kids}
        if t == 'IfElseBranchActivity':
            if 'fieldcondition' in p:
                self.why.add('a condition form the engine does not read')
                return {**out, 'type': 'branch', 'when': [], 'do': kids}
            when = None if str(p.get('truecondition', '')) == '1' else conds(p.get('mixedcondition'), self.et)
            return {**out, 'type': 'branch', 'when': when, 'do': kids}
        if t == 'SetFieldActivity':
            return {**out, 'type': 'set', 'fields': {k: option_id(self.et, k, v) for k, v in p['FieldValue'].items()}}
        if t == 'CrmChangeStatusActivity':
            return {**out, 'type': 'move', 'stage': p['TargetStatus']}
        if t == 'CrmSendEmailActivity':
            if key not in self.email_keys:
                self.why.add('an e-mail not in crm/data/emails/robots.json (' + key + ')')
            return {**out, 'type': 'email', 'key': key}
        if t in ('RobotDelayActivity', 'DelayActivity'):
            w = {**out, 'type': 'wait'}
            if p.get('TimeoutTime'):
                w['until'] = p['TimeoutTime']
            else:
                w['after'] = f"{p.get('TimeoutDuration') or 0}{p.get('TimeoutDurationType') or 's'}"
            if p.get('WaitWorkDayUser'):
                w['workDayOf'] = p['WaitWorkDayUser']
            return w
        if t == 'CrmCreateDynamicActivity':
            et = int(p['DynamicTypeId'])
            raw = p['DynamicEntitiesFields']
            fields = json.loads(raw) if isinstance(raw, str) else raw
            pre = f'{et}_'
            fields = {k[len(pre):] if k.startswith(pre) else k: v for k, v in fields.items()}
            fields = {k: option_id(et, k, v) for k, v in fields.items() if v not in ('', None, [])}
            return {**out, 'type': 'create', 'entityTypeId': et, 'fields': fields}
        if t == 'SocNetMessageActivity':
            return {**out, 'type': 'todo', 'to': p['MessageUserTo'], 'text': p['MessageText']}
        if t == 'Task2Activity':
            f = p['Fields']
            return {**out, 'type': 'todo', 'to': f.get('RESPONSIBLE_ID'), 'text': (f.get('TITLE') or '') + '\n' +
                    (f.get('DESCRIPTION') or ''), 'due': f.get('DEADLINE') or ''}
        if t == 'CrmCreateToDoActivity':
            return {**out, 'type': 'todo', 'to': p['Responsible'], 'text': (p.get('Subject') or '') + '\n' +
                    (p.get('Description') or ''), 'due': p.get('Deadline') or ''}
        if t == 'CrmChangeResponsibleActivity':
            return {**out, 'type': 'responsible', 'to': p['Responsible']}
        if t in ('CrmCopyDealActivity', 'CrmCopyDynamicActivity'):
            # A copy of the record in another pipeline (its stage's robots then run there).
            c = {**out, 'type': 'copy', 'name': p.get('DealTitle') or p.get('ItemTitle') or '{=Document:TITLE}',
                 'category': int(str(p['CategoryId']).strip('"')), 'stage': p['StageId']}
            if people(p.get('Responsible')):
                c['to'] = people(p['Responsible'])
            return c
        if t in ('CrmChangeDealCategoryActivity', 'CrmChangeDynamicCategoryActivity'):
            return {**out, 'type': 'move', 'stage': p['StageId'], 'category': int(str(p['CategoryId']).strip('"'))}
        if t == 'CrmCreateCallActivity':
            # A planned call becomes a staff to-do at the call's time.
            return {**out, 'type': 'todo', 'to': p['Responsible'], 'text': 'Call: ' + (p.get('Subject') or '') + '\n' +
                    (p.get('Description') or ''), 'due': p.get('StartTime') or ''}
        if t == 'CrmControlNotifyActivity':
            # To the responsible person's head (or the person, when ToHead is N).
            to = 'head' if p.get('ToHead', 'Y') != 'N' else '{=Document:ASSIGNED_BY_ID}'
            return {**out, 'type': 'todo', 'to': to, 'text': p.get('MessageText') or ''}
        if t == 'CrmSetObserverField':
            return {**out, 'type': 'observers', 'to': people(p.get('Observers')) or [],
                    'action': p.get('ActionOnObservers') or 'add'}
        if t == 'CrmGetDynamicInfoActivity':
            # Reads the first other item that matches; later steps read its fields as {=<this step's id>:FIELD}.
            et = int(str(p['DynamicTypeId']).strip('"'))
            fields = p.get('ReturnFields') or []
            if isinstance(fields, str):
                fields = json.loads(fields)
            return {**out, 'type': 'read', 'entityTypeId': et, 'filter': item_filter(p.get('DynamicFilterFields'), et),
                    'read': fields}
        if t == 'CrmUpdateDynamicActivity':
            et = int(str(p['DynamicTypeId']).strip('"'))
            raw = p['DynamicEntitiesFields']
            fields = json.loads(raw) if isinstance(raw, str) else raw
            pre = f'{et}_'
            fields = {k[len(pre):] if k.startswith(pre) else k: option_id(et, k, v) for k, v in fields.items()}
            u = {**out, 'type': 'update', 'entityTypeId': et, 'fields': fields}
            if str(p.get('DynamicId') or '').strip('"'):
                u['itemId'] = str(p['DynamicId']).strip('"')
            else:
                u['filter'] = item_filter(p.get('DynamicFilterFields'), et)
            return u
        self.why.add(UNSUPPORTED.get(t, 'a step the engine does not do (' + t + ')'))
        return {**out, 'type': 'unsupported', 'step': t}

    def build(self):
        tree = [k for k in (self.node(c) for c in self.d['TEMPLATE_DATA']['TEMPLATE']) if k]
        out = {'id': self.id, 'stage': self.d['DOCUMENT_STATUS'], 'tree': tree}
        if self.id in ELSEWHERE:
            self.why.add(ELSEWHERE[self.id])
        if self.why:
            out['stays'] = sorted(self.why)
        return out


def has_steps(nodes):
    for n in nodes:
        if n['type'] not in ('seq', 'par', 'if', 'branch') or has_steps(n.get('do') or n.get('branches') or []):
            return True
    return False


def main():
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    export = sys.argv[1]
    email_keys = {e['key'] for e in json.load(open(EMAILS, encoding='utf-8'))['emails']}
    with open(ENUMS_CSV, encoding='utf-8-sig') as f:
        for r in csv.reader(f):
            if r[0].isdigit() and r[6]:
                XML_IDS[(int(r[0]), r[2], r[6])] = r[4]
    names = {}
    with open(ROBOTS_CSV, encoding='utf-8-sig') as f:
        for r in csv.DictReader(f):
            names[int(r['template_id'])] = (r['entity'], r['category'])
    stage_names = {}
    with open(STAGES_CSV, encoding='utf-8-sig') as f:
        for r in csv.DictReader(f):
            sid = r['stage_id']
            if r['entityTypeId'] == '2':
                sid = sid if r['categoryId'] == '0' or ':' in sid else f"C{r['categoryId']}:{sid}"
            stage_names[sid] = r['stage_name']
    pipelines = {}
    for path in sorted(glob.glob(os.path.join(export, 'BIZPROC_MAIN', '*.json'))):
        with open(path, encoding='utf-8') as f:
            d = json.load(f)
        if d.get('SYSTEM_CODE') != 'bitrix_bizproc_automation' or not d.get('DOCUMENT_STATUS'):
            continue
        doc, stage = d['DOCUMENT_TYPE'], d['DOCUMENT_STATUS']
        if doc == 'DEAL':
            et = 2
            m = re.match(r'C(\d+):', stage)
            cat = int(m.group(1)) if m else 0
        elif doc.startswith('DYNAMIC_'):
            et = int(doc.split('_')[1])
            m = re.match(r'DT\d+_(\d+):', stage)
            if not m:
                continue
            cat = int(m.group(1))
        else:
            continue
        if et == 1038:
            continue  # course.json
        if f'{et}-{cat}' in CODE:
            continue  # written as Go code
        t = Template(d, email_keys).build()
        if not has_steps(t['tree']):
            continue
        key = f'{et}-{cat}'
        entity, category = names.get(d['ID'], ('', ''))
        p = pipelines.setdefault(key, {'pipeline': key, 'entityTypeId': et, 'categoryId': cat,
                                       'name': (category or entity or key).strip(), 'entity': entity,
                                       'about': PIPELINES.get(key, ('', ''))[1], 'templates': []})
        stage = stage_names.get(t['stage'])
        t = {'id': t['id'], 'stage': t['stage'], 'stageName': stage or '', **{k: v for k, v in t.items() if k not in ('id', 'stage')}}
        p['templates'].append(t)
    os.makedirs(OUT, exist_ok=True)
    for old in glob.glob(os.path.join(OUT, '*.json')):
        os.remove(old)
    rows = []
    for key, p in sorted(pipelines.items(), key=lambda kv: (kv[1]['entityTypeId'], kv[1]['categoryId'])):
        p['templates'].sort(key=lambda t: t['id'])
        if key not in PIPELINES:
            print(f'{key}: not in PIPELINES, named "unnamed": add a name and a line saying what it is')
        name = f"{key}-{PIPELINES.get(key, ('unnamed', ''))[0]}.json"
        with open(os.path.join(OUT, name), 'w', encoding='utf-8') as f:
            json.dump(p, f, ensure_ascii=False, indent=1)
            f.write('\n')
        runs = sum(1 for t in p['templates'] if 'stays' not in t)
        rows.append((name, p, runs))
        print(f"{key:10} {p['name'][:30]:30} {runs}/{len(p['templates'])} stages run here")
    write_readme(rows)


def write_readme(rows):
    out = [README_HEAD]
    out.append('| File | Bitrix24 | What it is | Stages here |')
    out.append('|---|---|---|---|')
    for name, p, runs in rows:
        where = f"{p['entity'] or 'Deal'} · {p['name']}"
        out.append(f"| `{name}` | {where} | {p['about']} | {runs} of {len(p['templates'])} |")
    out.append('')
    out.append('## Stage by stage')
    out.append('')
    for name, p, _ in rows:
        out.append(f'### `{name}`')
        out.append('')
        out.append('| Template | Stage | Where it runs |')
        out.append('|---|---|---|')
        for t in p['templates']:
            where = 'Our app' if 'stays' not in t else 'Bitrix24: ' + '; '.join(t['stays'])
            out.append(f"| {t['id']} | {t['stageName'] or t['stage']} (`{t['stage']}`) | {where} |")
        out.append('')
    with open(os.path.join(OUT, 'README.md'), 'w', encoding='utf-8') as f:
        f.write('\n'.join(out))


README_HEAD = """# Pipeline robots

Bitrix24's automation robots, one file per pipeline, run by our app's robot engine (`../../../bizproc.go`).
**Generated: don't edit by hand.** Rebuild from a fresh portal export (see `AGENTS.md`, Bitrix24):

```
python3 -I docs/bitrix-architecture/tools/robots_from_export.py docs/bitrix-exports
```

File names are `<entity type>-<category>-<name>.json`: the first two numbers are the pipeline's key (the switch in
Settings → Automation), the name is from `PIPELINES` in the script. Deals are entity type 2, smart processes (SPA)
1042 and up. The Сургалт course (SPA 1038) is `../course.json`, written by hand.

## Reading a file

- `pipeline`, `entityTypeId`, `categoryId`: which pipeline. `entity`, `name`: as Bitrix24 shows them. `about`: what it is.
- `templates`: one per stage that has robots. `id` is the Bitrix24 robot template (`template_id` in
  `docs/bitrix-architecture/automation-robots.csv`), `stage`/`stageName` the stage it belongs to.
- `stays`: the stage keeps running in Bitrix24, and why. Without it, our app can run the stage once its pipeline is On.
- `tree`: the robots, in order. Each step has its Bitrix24 `title` and a `type`:
  - `seq` steps one after another; `par` parallel lines (run in order here); `if` with `branches`, each with `when`
    (groups of conditions: any group, all conditions in it; none = otherwise);
  - `set` fields; `move` to a stage; `email` (its `key` in `crm/data/emails/robots.json`); `wait` (`after` a length
    or `until` a time); `create` a new item; `todo` for staff (Bitrix24's notify, task and to-do robots);
    `responsible` person; `copy` the record into another pipeline (`category`, `stage`); `observers` added;
    `read` another item (first match of `filter`; later steps read `{=<its id>:FIELD}`); `update` other items.
    A planned call and a "notify the head" robot are `todo`s (`to: "head"` is the responsible person's head).
  - Values may hold `{=Document:FIELD}` (the record's field), `{=Document:CONTACT.NAME}` and formulas
    (`=dateadd(...)`, `=settime(...)`, `=if(...)`). List values are option ids (`enum-options.csv`).

## Pipelines

"""



if __name__ == '__main__':
    main()
