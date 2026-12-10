#!/usr/bin/env python3
"""Refresh docs/bitrix-architecture from a newer Bitrix24 configuration export.

    python3 -I docs/bitrix-architecture/tools/refresh_from_export.py <unzipped export> [--check]

It reads the raw export (CRM_STATUS, CRM_FIELDS, CRM_DETAIL_CONFIGURATION, BIZPROC_MAIN, BIZPROC_CRM_TRIGGER,
CRM_ROLE, CRM_DYNAMIC_TYPES) and rewrites portal-schema.json and the five CSVs next to it.

The previous portal-schema.json is the base. Stages, fields, list options, card layouts, triggers and roles are
rebuilt from the export. Robots are rebuilt per automation template, but a template whose robots (type, title,
active) are the same as before keeps its old, hand-checked robot rows, so only changed templates are re-read.
Run with --check to see how closely the robot reader matches those old rows.

Secrets: webhook keys, tokens and REST paths are masked as *** on the way in. Never commit the export itself.
"""
import csv
import glob
import json
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
DOCS = os.path.dirname(HERE)
SCHEMA = os.path.join(DOCS, 'portal-schema.json')

CONTAINERS = {'SequentialWorkflowActivity', 'ParallelActivity', 'SequenceActivity', 'IfElseActivity',
              'IfElseBranchActivity'}
DOC_REF = re.compile(r'\{=Document:([A-Z0-9_]+)')


def read(dirpath, rel):
    with open(os.path.join(dirpath, rel), encoding='utf-8') as fh:
        return json.load(fh)


def mask(url):
    if not isinstance(url, str):
        return url
    url = re.sub(r'((?:key|token|secret|auth|password)=)[^&\s]+', r'\1***', url, flags=re.I)
    url = re.sub(r'(/rest/\d+/)[^/\s]+', r'\1***', url)
    return url


def semantics(s):
    return 'success' if s == 'S' else 'failure' if s == 'F' else 'process'


def entity_key(type_id):
    return 'deal' if type_id == 2 else f'spa_{type_id}'


class Export:
    def __init__(self, d, old):
        self.d = d
        self.old = old
        self.types = read(d, 'CRM_DYNAMIC_TYPES/types.json')['list']
        self.by_type = {t['ENTITY_TYPE_ID']: t for t in self.types}
        self.uf_to_type = {f"CRM_{t['ID']}": t['ENTITY_TYPE_ID'] for t in self.types}

    # ---------- stages
    def status_files(self):
        out = {}
        for f in sorted(os.listdir(os.path.join(self.d, 'CRM_STATUS'))):
            out[f[:-5]] = read(self.d, f'CRM_STATUS/{f}')
        return out

    def stages(self, items):
        rows = [{'statusId': s['STATUS_ID'], 'name': s['NAME'], 'sort': int(s['SORT']),
                 'semantics': semantics(s.get('SEMANTICS')), 'system': s.get('SYSTEM') == 'Y',
                 'color': (s.get('COLOR') or '').lower() or None} for s in items]
        return sorted(rows, key=lambda r: r['sort'])

    def build_pipelines(self):
        st = self.status_files()
        deals = []
        for key, data in st.items():
            m = re.fullmatch(r'DEAL_STAGE(?:_(\d+))?', key)
            if not m:
                continue
            cat = int(m.group(1) or 0)
            old = next((p for p in self.old['dealPipelines'] if p['categoryId'] == cat), {})
            deals.append({'entityTypeId': 2, 'categoryId': cat,
                          'name': (data.get('ENTITY') or {}).get('CATEGORY_NAME') or old.get('name') or 'Default pipeline',
                          'stagePrefix': f'C{cat}:' if cat else '(none)', 'statusEntityId': key,
                          'stages': self.stages(data['ITEMS'])})
        deals.sort(key=lambda p: p['categoryId'])
        sps = []
        for t in sorted(self.types, key=lambda t: t['ENTITY_TYPE_ID']):
            et = t['ENTITY_TYPE_ID']
            old = next((s for s in self.old['smartProcesses'] if s['entityTypeId'] == et), None)
            cats = []
            for key, data in st.items():
                m = re.fullmatch(rf'DYNAMIC_{et}_STAGE_(\d+)', key)
                if not m:
                    continue
                e = data.get('ENTITY') or {}
                cat = int(m.group(1))
                cats.append({'entityTypeId': et, 'categoryId': cat, 'name': e.get('CATEGORY_NAME'),
                             'isDefault': bool(e.get('IS_DEFAULT_CATEGORY')), 'stagePrefix': f'DT{et}_{cat}:',
                             'statusEntityId': key, 'stages': self.stages(data['ITEMS'])})
            cats.sort(key=lambda c: c['categoryId'])
            feats = {k: v for k, v in t.items() if k.startswith('IS_') and v is True}
            sp = {'entityTypeId': et, 'title': t['TITLE'], 'typeId': t['ID'], 'ufEntityId': f"CRM_{t['ID']}",
                  'ufPrefix': f"UF_CRM_{t['ID']}_", 'restCamelPrefix': f"ufCrm{t['ID']}_",
                  'bizprocDocumentType': f'DYNAMIC_{et}', 'stagePrefix': f'DT{et}_<categoryId>:',
                  'features': (old or {}).get('features') if old and set((old or {}).get('features', {})) == set(feats) else feats,
                  'categories': cats}
            sps.append(sp)
        other = dict(self.old.get('otherStatusLists', {}))
        for key in other:
            if key in st and 'values' in other[key]:
                other[key] = {**other[key], 'values': [{'statusId': s['STATUS_ID'], 'name': s['NAME']} for s in st[key]['ITEMS']]}
            elif key in st and 'stages' in other[key]:
                other[key] = {**other[key], 'stages': self.stages(st[key]['ITEMS'])}
        return deals, sps, other

    def stage_names(self, deals, sps):
        names = {}
        for p in deals:
            for s in p['stages']:
                names[s['statusId']] = s['name']
        for sp in sps:
            for c in sp['categories']:
                for s in c['stages']:
                    names[s['statusId']] = s['name']
        return names

    # ---------- fields
    def card_layouts(self):
        out = {}
        for f in sorted(os.listdir(os.path.join(self.d, 'CRM_DETAIL_CONFIGURATION'))):
            data = read(self.d, f'CRM_DETAIL_CONFIGURATION/{f}')
            secs = []
            for sec in data.get('DATA') or []:
                secs.append({'section': sec.get('title'), 'fields': [e['name'] for e in sec.get('elements', [])]})
            out[data['ENTITY']] = secs
        return out

    def build_fields(self, cards):
        old_by = {f['field']: f for f in self.old['fields']}
        on_cards = {}
        for card, secs in cards.items():
            for s in secs:
                for name in s['fields']:
                    on_cards.setdefault(name, []).append(card)
        out = []
        for path in sorted(glob.glob(os.path.join(self.d, 'CRM_FIELDS', '*.json'))):
            data = json.load(open(path, encoding='utf-8'))
            items = data.get('ITEMS') or []
            items = items if isinstance(items, list) else list(items.values())
            for it in items:
                ent = it['ENTITY_ID']
                if ent == 'CRM_DEAL':
                    et, key = 2, 'deal'
                elif ent == 'CRM_CONTACT':
                    et, key = 3, 'contact'
                elif ent == 'CRM_COMPANY':
                    et, key = 4, 'company'
                elif ent in self.uf_to_type:
                    et = self.uf_to_type[ent]
                    key = entity_key(et)
                else:
                    continue
                name = it['FIELD_NAME']
                camel = 'uf' + ''.join(p.capitalize() if i else p.capitalize() for i, p in enumerate(name[3:].lower().split('_')))
                camel = camel[:2] + camel[2:]
                old = old_by.get(name, {})
                label = it.get('EDIT_FORM_LABEL') or it.get('LIST_COLUMN_LABEL') or old.get('label') or ''
                if isinstance(label, dict):
                    label = label.get('mn') or label.get('en') or next(iter(label.values()), name)
                row = {'entity': key, 'entityTypeId': et, 'ufEntityId': ent, 'field': name,
                       'restCamel': old.get('restCamel') or camel, 'label': label, 'type': it['USER_TYPE_ID'],
                       'multiple': it.get('MULTIPLE') == 'Y', 'mandatory': it.get('MANDATORY') == 'Y',
                       'userFieldId': int(it['ID']), 'sort': int(it.get('SORT') or 0),
                       'help': (it.get('HELP_MESSAGE') if isinstance(it.get('HELP_MESSAGE'), str) else '') or ''}
                settings = it.get('SETTINGS') or {}
                if settings.get('IBLOCK_ID'):
                    row['iblockId'] = int(settings['IBLOCK_ID'])
                if it.get('LIST'):
                    lst = it['LIST'].values() if isinstance(it['LIST'], dict) else it['LIST']
                    row['options'] = [{'id': int(o['ID']), 'value': o['VALUE'], 'xmlId': o.get('XML_ID'),
                                       'sort': int(o.get('SORT') or 0), 'default': o.get('DEF') == 'Y'} for o in lst]
                for k in ('display', 'defaultCurrency', 'statusEntity', 'crmLinks'):
                    if k in old:
                        row[k] = old[k]
                if it['USER_TYPE_ID'] == 'boolean' and 'display' not in row and settings.get('DISPLAY'):
                    row['display'] = settings['DISPLAY']
                if it['USER_TYPE_ID'] == 'money' and 'defaultCurrency' not in row and settings.get('DEFAULT_CURRENCY'):
                    row['defaultCurrency'] = settings['DEFAULT_CURRENCY']
                row['onCards'] = sorted(set(on_cards.get(name, [])))
                row['retiring'] = 'ашиглалтаас гарах' in label
                row['sensitive'] = old.get('sensitive', bool(re.search(
                    r'паспорт|пасспорт|регистр|данс|хуулга|нууц|баталгаа|виз', label, re.I)))
                out.append(row)
        order = {f['field']: i for i, f in enumerate(self.old['fields'])}
        out.sort(key=lambda f: (order.get(f['field'], 10**6), f['entity'], f['field']))
        return out

    # ---------- triggers
    def option_labels(self, fields):
        lab = {}
        for f in fields:
            for o in f.get('options', []):
                lab[(f['field'], o['xmlId'])] = o['value']
                lab[(f['field'], str(o['id']))] = o['value']
        return lab

    def cond(self, c, labels, names):
        row = {'field': c.get('field'), 'operator': c.get('operator'), 'value': c.get('value')}
        v = c.get('value')
        if isinstance(v, str) and (c.get('field'), v) in labels:
            row['valueLabel'] = labels[(c.get('field'), v)]
        elif isinstance(v, str) and v in names:
            row['stageName'] = names[v]
        return row

    def build_triggers(self, labels, names):
        out = []
        for path in glob.glob(os.path.join(self.d, 'BIZPROC_CRM_TRIGGER', '*.json')):
            t = json.load(open(path, encoding='utf-8'))
            rules = t.get('APPLY_RULES') or {}
            if not isinstance(rules, dict):
                rules = {}
            items = ((rules.get('Condition') or {}).get('items')) or []
            out.append({'triggerId': int(t['ID']), 'name': t['NAME'], 'code': t['CODE'],
                        'entityTypeId': int(t['ENTITY_TYPE_ID']), 'movesToStage': t['ENTITY_STATUS'],
                        'movesToStageName': names.get(t['ENTITY_STATUS']),
                        'watchFields': rules.get('fields') or [], 'allowBackwards': rules.get('ALLOW_BACKWARDS'),
                        'conditions': [self.cond(i[0], labels, names) for i in items if i and isinstance(i[0], dict)]})
        out.sort(key=lambda t: t['triggerId'])
        return out

    # ---------- robots
    def doc_type(self, x):
        if x['DOCUMENT_TYPE'] == 'DEAL':
            return 2, ['crm', 'CCrmDocumentDeal', 'DEAL']
        if x['DOCUMENT_TYPE'] == 'LEAD':
            return 1, ['crm', 'CCrmDocumentLead', 'LEAD']
        m = re.fullmatch(r'DYNAMIC_(\d+)', x['DOCUMENT_TYPE'])
        if m:
            return int(m.group(1)), ['crm', 'Bitrix\\Crm\\Integration\\BizProc\\Document\\Dynamic', x['DOCUMENT_TYPE']]
        return None, None

    def groups(self, props, labels, names):
        # One flat list per branch, as the earlier dictionary records it (AND/OR joiners are not kept).
        raw = props.get('mixedcondition') or props.get('fieldcondition') or []
        items = []
        for c in raw:
            if isinstance(c, list):
                c = {'field': c[0], 'operator': c[1], 'value': c[2]}
            items.append(self.cond(c, labels, names))
        return [items] if items else []

    def robot(self, a, tpl, conds, names):
        p = a.get('Properties') or {}
        r = {'templateId': tpl['templateId'], 'entityTypeId': tpl['entityTypeId'], 'stage': tpl['stage'],
             'stageName': tpl['stageName'], 'type': a['Type'], 'title': p.get('Title'),
             'active': a.get('Activated', 'Y') != 'N', 'conditions': conds}
        tgt = p.get('TargetStatus') or p.get('StageId') or p.get('TargetStageId')
        if p.get('CategoryId') not in (None, ''):
            r['targetCategoryId'] = str(p['CategoryId'])
        if tgt:
            r['targetStage'] = tgt
            r['targetStageName'] = names.get(tgt)
        dyn = p.get('DynamicTypeId') or p.get('DynamicId')
        if dyn:
            r['targetEntityTypeId'] = str(dyn)
        if a['Type'] in ('RobotDelayActivity', 'DelayActivity'):
            r['delay'] = {k: v for k, v in p.items() if k.startswith('Timeout')}
        if p.get('Handler'):
            r['handler'] = mask(p['Handler'])
        writes = None
        if isinstance(p.get('FieldValue'), dict):
            writes = sorted(p['FieldValue'])
        dyn_fields = p.get('DynamicEntitiesFields')
        if isinstance(dyn_fields, dict) and dyn:
            pre = f'{dyn}_'
            set_ = {k[len(pre):]: v for k, v in dyn_fields.items() if k.startswith(pre) and v not in (None, '', [])}
            writes = sorted(set_)
            if set_.get('STAGE_ID'):
                r['targetStage'] = set_['STAGE_ID']
                r['targetStageName'] = names.get(set_['STAGE_ID'])
            if set_.get('CATEGORY_ID'):
                r['targetCategoryId'] = str(set_['CATEGORY_ID'])
        if writes is not None:
            r['writes'] = writes
        reads = sorted({f for f in DOC_REF.findall(json.dumps(p, ensure_ascii=False)) if f.startswith('UF_')})
        if reads:
            r['reads'] = reads
        if a['Type'] == 'CrmSendEmailActivity':
            r['emailTemplateId'] = p.get('EmailTemplateId') or None
        if a['Type'] == 'CrmAddProductRow':
            r['productId'] = p.get('ProductId')
            r['price'] = p.get('ProductPrice')
            r['discount'] = p.get('DiscountValue')
        if p.get('TemplateId') and 'Document' in a['Type']:
            r['documentTemplateId'] = str(p['TemplateId'])
        resp = p.get('Responsible') or p.get('RESPONSIBLE_ID') or (p.get('Fields') or {}).get('RESPONSIBLE_ID')
        if resp:
            r['responsible'] = resp
        return r

    def walk(self, node, tpl, conds, out, labels, names):
        t = node.get('Type')
        if t == 'IfElseActivity':
            for br in node.get('Children', []):
                g = self.groups(br.get('Properties') or {}, labels, names)
                if (br.get('Properties') or {}).get('truecondition'):
                    g = []
                inner = conds + g if conds and g else (g or conds)
                for ch in br.get('Children', []):
                    self.walk(ch, tpl, inner, out, labels, names)
            return
        if t in CONTAINERS:
            for ch in node.get('Children', []):
                self.walk(ch, tpl, conds, out, labels, names)
            return
        out.append(self.robot(node, tpl, conds, names))

    def build_robots(self, labels, names):
        templates, robots = [], []
        for path in glob.glob(os.path.join(self.d, 'BIZPROC_MAIN', '*.json')):
            x = json.load(open(path, encoding='utf-8'))
            et, dt = self.doc_type(x)
            if et is None:
                continue
            auto = int(x.get('AUTO_EXECUTE') or 0)
            stage = x.get('DOCUMENT_STATUS') or ''
            tpl = {'templateId': int(x['ID']), 'entityTypeId': et, 'documentType': dt,
                   'kind': 'automation (stage robots)' if x.get('SYSTEM_CODE') == 'bitrix_bizproc_automation' or stage
                   else 'workflow (Workflow Designer)',
                   'autoExecute': auto, 'stage': stage, 'stageName': names.get(stage), 'name': x.get('NAME'),
                   'parameters': list((x['TEMPLATE_DATA'].get('PARAMETERS') or {}).keys())
                   if isinstance(x['TEMPLATE_DATA'].get('PARAMETERS'), dict) else []}
            rs = []
            for node in x['TEMPLATE_DATA'].get('TEMPLATE') or []:
                self.walk(node, tpl, [], rs, labels, names)
            tpl['robotCount'] = len(rs)
            tpl['activeRobotCount'] = sum(1 for r in rs if r['active'])
            templates.append(tpl)
            robots.extend(rs)
        return templates, robots


def sig(rows):
    return [(r['type'], r['title'], r['active']) for r in rows]


def merge_robots(old, new_templates, new_robots, check=False):
    old_by = {}
    for r in old['robots']:
        old_by.setdefault(r['templateId'], []).append(r)
    old_tpl = {t['templateId']: t for t in old['workflowTemplates']}
    new_by = {}
    for r in new_robots:
        new_by.setdefault(r['templateId'], []).append(r)
    robots, changed, same, fidelity = [], [], 0, [0, 0]
    templates = []
    for t in sorted(new_templates, key=lambda t: t['templateId']):
        tid = t['templateId']
        nr = new_by.get(tid, [])
        orows = old_by.get(tid)
        if sig(orows or []) == sig(nr):
            same += 1
            for o, n in zip(orows or [], nr):
                o = dict(o, stage=n['stage'], stageName=n['stageName'])
                if 'targetStage' in o:
                    o['targetStageName'] = n.get('targetStageName', o.get('targetStageName'))
                robots.append(o)
                if check:
                    keys = ('targetStage', 'targetCategoryId', 'writes', 'targetEntityTypeId')
                    fidelity[0] += 1
                    fidelity[1] += all(o.get(k) == n.get(k) for k in keys)
            templates.append({**old_tpl.get(tid, t), 'stage': t['stage'], 'stageName': t['stageName'], 'name': t['name']})
        else:
            changed.append(tid)
            robots.extend(nr)
            templates.append(t)
    gone = sorted(set(old_by) - set(new_by) - {t['templateId'] for t in new_templates})
    return templates, robots, {'unchanged': same, 'reread': changed, 'removed': gone, 'fidelity': fidelity}


def roles(d):
    out = {}
    for f in glob.glob(os.path.join(d, 'CRM_ROLE', '*.json')):
        for r in json.load(open(f, encoding='utf-8')).get('roles') or []:
            out[r['ID']] = r['NAME']
    return [{'id': k, 'name': v} for k, v in sorted(out.items(), key=lambda kv: int(kv[0]))]


def write_csvs(s):
    names = {}
    for p in s['dealPipelines']:
        for st in p['stages']:
            names[st['statusId']] = (p['name'], 'Deal')
    ents = {2: 'Deal'}
    for sp in s['smartProcesses']:
        ents[sp['entityTypeId']] = f"SPA {sp['entityTypeId']} {sp['title']}"

    def w(name, header, rows):
        with open(os.path.join(DOCS, name), 'w', encoding='utf-8-sig', newline='') as fh:
            cw = csv.writer(fh, lineterminator='\r\n')
            cw.writerow(header)
            cw.writerows(rows)

    rows = []
    for p in s['dealPipelines']:
        for st in p['stages']:
            rows.append([2, 'Deal', p['categoryId'], p['name'], st['statusId'], st['name'], st['semantics'], st['sort']])
    for sp in s['smartProcesses']:
        for c in sp['categories']:
            for st in c['stages']:
                rows.append([sp['entityTypeId'], sp['title'], c['categoryId'], c['name'], st['statusId'], st['name'],
                             st['semantics'], st['sort']])
    w('stages.csv', ['entityTypeId', 'entity', 'categoryId', 'category_name', 'stage_id', 'stage_name', 'semantics', 'sort'], rows)

    cat_names = {}
    for p in s['dealPipelines']:
        for st in p['stages']:
            cat_names[st['statusId']] = p['name']
    for sp in s['smartProcesses']:
        for c in sp['categories']:
            for st in c['stages']:
                cat_names[st['statusId']] = c['name']

    written, cond_used, watched = {}, {}, {}
    for r in s['robots']:
        for f in r.get('writes', []):
            written.setdefault(f, set()).add(str(r['templateId']))
        for g in r['conditions']:
            for c in g:
                cond_used.setdefault(c['field'], set()).add(str(r['templateId']))
    for t in s['triggers']:
        for f in set(t['watchFields']) | {c['field'] for c in t['conditions']}:
            watched.setdefault(f, set()).add(str(t['triggerId']))
    j = lambda xs: ' '.join(sorted(xs, key=lambda x: int(x) if x.isdigit() else 0))
    rows, opts = [], []
    for f in s['fields']:
        rows.append([f['entityTypeId'], f['entity'], f['field'], f['restCamel'], f['label'], f['type'], int(f['multiple']),
                     int(f['mandatory']), f.get('iblockId', ''), ' '.join(f.get('crmLinks', [])) or f.get('statusEntity', ''),
                     len(f.get('options', [])), int(f['sensitive']), int(f['retiring']), ' '.join(f['onCards']),
                     j(written.get(f['field'], ())), j(cond_used.get(f['field'], ())), j(watched.get(f['field'], ())),
                     f['userFieldId']])
        for o in f.get('options', []):
            opts.append([f['entityTypeId'], f['entity'], f['field'], f['label'], o['id'], o['value'], o['xmlId'], o['sort'],
                         int(o['default'])])
    w('fields.csv', ['entityTypeId', 'entity', 'field', 'crm_item_camel_name', 'label', 'type', 'multiple', 'mandatory',
                     'iblock_id', 'link_targets', 'enum_option_count', 'sensitive_heuristic', 'label_says_retiring',
                     'shown_on_cards', 'written_by_robot_templates', 'used_in_robot_conditions', 'watched_by_triggers',
                     'user_field_id'], rows)
    w('enum-options.csv', ['entityTypeId', 'entity', 'field', 'field_label', 'option_id (use in REST writes)', 'option_label',
                           'xml_id (use in robot/trigger conditions)', 'sort', 'is_default'], opts)

    rows = []
    for r in s['robots']:
        cf = sorted({c['field'] for g in r['conditions'] for c in g})
        rows.append([r['templateId'], r['entityTypeId'], ents.get(r['entityTypeId'], r['entityTypeId']), r['stage'],
                     r['stageName'] or '', cat_names.get(r['stage'], ''), r['type'], r['title'], int(r['active']),
                     ' '.join(cf), ' '.join(r.get('writes', [])), ' '.join(r.get('reads', [])),
                     r.get('targetEntityTypeId', ''), r.get('targetCategoryId', ''), r.get('targetStage', ''),
                     r.get('documentTemplateId', ''), r.get('handler', ''),
                     json.dumps(r['delay'], ensure_ascii=False) if r.get('delay') else '',
                     str(r['responsible']) if isinstance(r.get('responsible'), list) else r.get('responsible', '')])
    w('automation-robots.csv', ['template_id', 'entityTypeId', 'entity', 'stage_id', 'stage_name', 'category', 'robot_type',
                                'title', 'active', 'condition_fields', 'writes_fields', 'reads_fields', 'target_entityTypeId',
                                'target_category', 'target_stage', 'doc_template_id', 'webhook_masked', 'delay', 'responsible'], rows)


def main():
    args = [a for a in sys.argv[1:] if not a.startswith('--')]
    check = '--check' in sys.argv
    if not args or not os.path.isdir(os.path.join(args[0], 'CRM_STATUS')):
        sys.exit(__doc__)
    old = json.load(open(SCHEMA, encoding='utf-8'))
    ex = Export(args[0], old)
    deals, sps, other = ex.build_pipelines()
    names = ex.stage_names(deals, sps)
    cards = ex.card_layouts()
    fields = ex.build_fields(cards)
    labels = ex.option_labels(fields)
    triggers = ex.build_triggers(labels, names)
    tpls, robots = ex.build_robots(labels, names)
    tpls, robots, report = merge_robots(old, tpls, robots, check)
    s = dict(old)
    s.update({'source': f"{os.path.basename(os.path.normpath(args[0]))} export, read-only; secrets masked; no record data",
              'smartProcesses': sps, 'dealPipelines': deals, 'otherStatusLists': other, 'fields': fields,
              'cardLayouts': cards, 'workflowTemplates': tpls, 'robots': robots, 'triggers': triggers,
              'crmRoles': roles(args[0]) or old['crmRoles']})
    dump = json.dumps(s, ensure_ascii=False, indent=1)
    for bad in re.findall(r'(?:key|token)=(?!\*\*\*)[^&"\s]+', dump):
        sys.exit(f'refusing to write: unmasked secret-like value {bad[:12]}...')
    with open(SCHEMA, 'w', encoding='utf-8') as fh:
        fh.write(dump + '\n')
    write_csvs(s)
    print(json.dumps({'smartProcesses': len(sps), 'dealPipelines': len(deals), 'fields': len(fields),
                      'templates': len(tpls), 'robots': len(robots), 'triggers': len(triggers),
                      **{k: v for k, v in report.items() if k != 'fidelity'},
                      'reader_matches_old_rows': f"{report['fidelity'][1]}/{report['fidelity'][0]}" if check else 'not checked'},
                     ensure_ascii=False))


if __name__ == '__main__':
    main()
