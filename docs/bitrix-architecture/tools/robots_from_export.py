#!/usr/bin/env python3
"""Bitrix24's automation robots as rules our app's robot engine runs (backend/internal/modules/crm/bizproc.go).

Usage (from the repo root; the export is the unzipped portal configuration, see AGENTS.md):

    python3 -I docs/bitrix-architecture/tools/robots_from_export.py docs/bitrix-exports

It reads every robot template (BIZPROC_MAIN/*.json: one per stage) and writes one file per pipeline to
backend/internal/modules/crm/data/robots/bizproc/<entity type>-<category>.json. Each template keeps its tree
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
    'CrmCopyDynamicActivity': 'copies the item', 'CrmCopyDealActivity': 'copies the deal',
    'CrmChangeDynamicCategoryActivity': 'moves the item to another pipeline',
    'CrmChangeDealCategoryActivity': 'moves the deal to another pipeline',
    'CrmConvertDocumentActivity': 'converts the deal (smart invoice)', 'CrmCreateCallActivity': 'plans a call',
    'CrmSetObserverField': 'sets observers', 'CrmControlNotifyActivity': "notifies the responsible person's head",
    'CrmGetDynamicInfoActivity': "reads another item's fields", 'CrmUpdateDynamicActivity': 'changes another item',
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
        t = Template(d, email_keys).build()
        if not has_steps(t['tree']):
            continue
        key = f'{et}-{cat}'
        entity, category = names.get(d['ID'], ('', ''))
        p = pipelines.setdefault(key, {'pipeline': key, 'entityTypeId': et, 'categoryId': cat,
                                       'name': (category or entity or key).strip(), 'templates': []})
        p['templates'].append(t)
    os.makedirs(OUT, exist_ok=True)
    for old in glob.glob(os.path.join(OUT, '*.json')):
        os.remove(old)
    for key, p in sorted(pipelines.items()):
        p['templates'].sort(key=lambda t: t['id'])
        with open(os.path.join(OUT, key + '.json'), 'w', encoding='utf-8') as f:
            json.dump(p, f, ensure_ascii=False, indent=1)
            f.write('\n')
        runs = sum(1 for t in p['templates'] if 'stays' not in t)
        print(f"{key:10} {p['name'][:30]:30} {runs}/{len(p['templates'])} stages run here")


if __name__ == '__main__':
    main()
