"""Turn the team's sheets into the dashboard's university requirements (backend/internal/modules/crm/data/requirements.json).

Usage (from the repo root, with openpyxl installed):
  python3 -I docs/requirements/convert.py BACHELOR.xlsx MASTER.xlsx SEOUL_D2.xlsx

BACHELOR / MASTER: the "Бакалавр/Магистр Материал бүрдүүлэлт" workbooks, downloaded from Drive as .xlsx. Each university has
three tabs per programme, "<Name> (MN)", "<Name> (MN+)" and "<Name> (KR)" (bachelor tabs end in "BACH"). Columns are found
from the header row (№ · Бүрдүүлэх материал · Хэлбэр · Тайлбар · Хаанаас авах); columns between "Бүрдүүлэх материал" and
"Хэлбэр" hold the papers of a bundle (the apostille, the language-school papers …). Merged cells decide which rows belong
to the same document, so documents that share one № (a few KR and MN+ tabs) stay separate. A row whose first cell is text
starts a section (НЭМЭЛТ МАТЕРИАЛ, … ТЭНЦСЭН ХАРИУ ГАРСНЫ ДАРААГААР) or is a warning (АНХААРАХ НЬ).

SEOUL_D2: the "СӨҮЛ Д2 мэдээлэл" workbook; its Forms tab lists the questions asked for the university applications.

Universities are matched to the app's schools through docs/requirements/school-names.json. Anything odd in the sheets
is kept as written and listed under "anomalies" in the output.
"""
import collections, hashlib, json, os, re, sys
import openpyxl

HDR = {'№': 'no', 'a': 'no', 'Бүрдүүлэх материал': 'material', 'Хэлбэр': 'form', 'Тайлбар': 'how', 'Хаанаас авах': 'where'}
TAB = re.compile(r"^(?P<name>.*?)\s*\(?\s*(?P<part>MN\+|MN|KR)\s*\)\s*(BACH)?\s*$")
HEADINGS = [
    (re.compile(r'НЭМЭЛТ\s+МАТЕРИАЛ', re.I), 'extra'),
    (re.compile(r'СУРГУУЛЬДАА\s+ТЭНЦСЭН', re.I), 'after_admission'),
    (re.compile(r'ЯРИЛЦЛАГАДАА\s+ТЭНЦСЭН', re.I), 'after_interview'),
]
NOTE = re.compile(r'^АНХААРАХ', re.I)
NUM = re.compile(r'^\d+(\.0+)?$')


def clean(v):
    if v is None:
        return ''
    if isinstance(v, float) and v.is_integer():
        v = int(v)
    t = str(v).replace('\u00a0', ' ').replace('\r', '')
    t = re.sub(r'[ \t]{2,}', ' ', t)
    t = re.sub(r' *\n *', '\n', t)
    t = re.sub(r'\n{2,}', '\n', t)
    return t.strip()


def slug(text, n=48):
    t = re.sub(r'[^\w]+', '-', text.lower(), flags=re.U).strip('-')
    return t[:n].strip('-') or 'item'


class Tab:
    def __init__(self, ws):
        self.ws = ws
        self.top = {}  # (row, col) -> (top row, top col) for merged cells
        for rng in ws.merged_cells.ranges:
            for r in range(rng.min_row, rng.max_row + 1):
                for c in range(rng.min_col, rng.max_col + 1):
                    self.top[(r, c)] = (rng.min_row, rng.min_col)
        self.span = {(g.min_row, g.min_col): (g.max_row, g.max_col) for g in ws.merged_cells.ranges}

    def tl(self, r, c):
        return self.top.get((r, c), (r, c))

    def fresh(self, r, c):
        """The cell's text if this cell starts it (not a continuation of a merge above or to the left)."""
        if self.tl(r, c) != (r, c):
            return ''
        return clean(self.ws.cell(r, c).value)

    def value(self, r, c):
        t = self.tl(r, c)
        return clean(self.ws.cell(*t).value)

    def width(self, r, c):
        """Last column of the merged range starting at (r, c)."""
        return self.span.get((r, c), (r, c))[1]


def parse_tab(ws, anomalies, where):
    t = Tab(ws)
    cols = {}
    for c in ws[1]:
        k = HDR.get(clean(c.value))
        if k:
            cols[k] = c.column
    if clean(ws.cell(1, 1).value) == 'a':
        anomalies.append({'where': where, 'what': 'header cell A1 reads "a" instead of "№"'})
    need = ('no', 'material', 'form', 'how', 'where')
    if any(k not in cols for k in need):
        raise SystemExit(f'{where}: header row not recognised: {[clean(c.value) for c in ws[1]]}')
    mat, form, how, src = cols['material'], cols['form'], cols['how'], cols['where']
    subs = list(range(mat + 1, form))
    group = 'main'
    out = []  # entries: items and notes, in sheet order
    cur = None
    cur_part = None
    note = None  # (entry, top-left of its label cell) while a warning's label cell runs over several rows
    seen_numbers = {}
    for r in range(2, ws.max_row + 1):
        row_has = any(t.fresh(r, c) for c in range(1, src + 1))
        if not row_has:
            continue
        a = t.fresh(r, 1)
        b = t.fresh(r, mat)
        if note and not a and not b and note[1] in (t.tl(r, 1), t.tl(r, mat)):
            more = ' '.join(x for x in (t.fresh(r, c) for c in range(2, src + 1)) if x)
            note[0]['text'] = (note[0]['text'] + '\n' + more).strip()
            continue
        note = None
        # Headings and warnings: text in the № column, or a warning in the material column.
        if a and not NUM.match(a):
            if NOTE.match(a):
                text = ' '.join(x for x in (t.fresh(r, c) for c in range(2, src + 1)) if x)
                out.append({'kind': 'note', 'group': group, 'text': text})
                note = (out[-1], t.tl(r, 1))
                cur = cur_part = None
                continue
            for rx, g in HEADINGS:
                if rx.search(a):
                    group = g
                    break
            else:
                anomalies.append({'where': f'{where}!A{r}', 'what': f'unrecognised heading {a!r}; kept the previous section'})
            cur = cur_part = None
            continue
        if b and NOTE.match(b):
            text = ' '.join(x for x in (t.fresh(r, c) for c in range(mat + 1, src + 1)) if x)
            out.append({'kind': 'note', 'group': group, 'text': text})
            note = (out[-1], t.tl(r, mat))
            cur = cur_part = None
            continue
        if b:  # a new item starts where its material cell starts
            num_tl = t.tl(r, 1)
            number = t.value(r, 1)
            number = str(int(float(number))) if NUM.match(number) else ''
            if number and num_tl in seen_numbers:
                anomalies.append({'where': f'{where}!B{r}', 'what': f'item {b[:60]!r} shares № {number} with {seen_numbers[num_tl][:60]!r}'})
            elif number:
                seen_numbers[num_tl] = b
            if not number:
                anomalies.append({'where': f'{where}!B{r}', 'what': f'item {b[:60]!r} has no №'})
            cur = {'kind': 'item', 'group': group, 'number': number, 'title': b, 'lines': [], 'parts': []}
            out.append(cur)
            cur_part = None
            spans_subs = t.width(r, mat) >= (subs[-1] if subs else mat)
            cur['_mat_tl'] = (r, mat)
            cur['_spans'] = spans_subs
        elif cur is None:
            anomalies.append({'where': f'{where}!row {r}', 'what': 'text outside any item: ' + ' | '.join(
                x for x in (t.fresh(r, c) for c in range(1, src + 1)) if x)[:160]})
            continue
        # Parts: a fresh value in a part column that the material cell doesn't cover.
        if subs and not (t.tl(r, mat) == cur['_mat_tl'] and cur['_spans']):
            ptext = ' '.join(x for x in (t.fresh(r, c) for c in subs) if x)
            if ptext:
                cur_part = {'title': ptext, 'lines': []}
                cur['parts'].append(cur_part)
        line = {'form': t.fresh(r, form), 'how': t.fresh(r, how), 'where': t.fresh(r, src)}
        line = {k: ('' if v == '-' else v) for k, v in line.items()}
        if any(line.values()):
            (cur_part['lines'] if cur_part is not None else cur['lines']).append(line)
    for e in out:
        e.pop('_mat_tl', None)
        e.pop('_spans', None)
        if e['kind'] == 'item' and len(e['parts']) == 1 and not e['lines']:
            # One document written across the material and part columns (Shinansan's MN+ tab): same as one cell elsewhere.
            p = e['parts'].pop()
            e['title'] = (e['title'].rstrip(' :') + ': ' + p['title']).strip()
            e['lines'] = p['lines']
        if e['kind'] == 'item' and e['parts'] and e['lines']:
            anomalies.append({'where': where, 'what': f'item {e["title"][:60]!r} has lines before its first part'})
    return out


def section_of(part, group):
    if part == 'MN':
        return 'mn'
    if part == 'MN+':
        return 'mn_plus'
    return {'main': 'kr', 'extra': 'kr_extra', 'after_admission': 'kr_after_admission', 'after_interview': 'kr_after_interview'}[group]


def build(path, degree, anomalies):
    wb = openpyxl.load_workbook(path, data_only=True)
    schools = collections.OrderedDict()
    tabs = 0
    for ws in wb.worksheets:
        m = TAB.match(ws.title)
        if not m:
            if ws.max_row > 1 or ws['A1'].value is not None:
                anomalies.append({'where': f'{degree}!{ws.title}', 'what': 'tab not named "<school> (MN|MN+|KR)"; skipped'})
            continue
        name, part = m.group('name').strip(), m.group('part')
        key = name.lower().replace('’', "'")
        where = f'{degree}!{ws.title.strip()}'
        if not re.search(r'\)\s*(BACH)?\s*$', ws.title) or '(' not in ws.title:
            anomalies.append({'where': where, 'what': 'tab name is missing its opening "("'})
        s = schools.setdefault(key, {'sheet_name': name, 'tabs': {}, 'entries': []})
        if part in s['tabs']:
            raise SystemExit(f'{where}: second {part} tab for {name}')
        s['tabs'][part] = ws.title.strip()
        tabs += 1
        entries = parse_tab(ws, anomalies, where)
        for e in entries:
            e['section'] = section_of(part, e.pop('group'))
            if part != 'KR' and e['section'] != section_of(part, 'main'):
                anomalies.append({'where': where, 'what': f'section heading inside an {part} tab'})
        s['entries'].extend(entries)
    for key, s in schools.items():
        missing = [p for p in ('MN', 'MN+', 'KR') if p not in s['tabs']]
        if missing:
            anomalies.append({'where': f'{degree}!{s["sheet_name"]}', 'what': f'missing tabs {missing}'})
        order = {'mn': 0, 'mn_plus': 1, 'kr': 2, 'kr_extra': 3, 'kr_after_interview': 4, 'kr_after_admission': 5}
        # Keep sheet order inside a section; sections in a fixed order (KR's headings may come in any order).
        s['entries'].sort(key=lambda e: order[e['section']])
        used = collections.Counter()
        for i, e in enumerate(s['entries']):
            e['position'] = i + 1
            base = f"{e['section']}.{slug(e['title'] if e['kind'] == 'item' else 'note')}"
            used[base] += 1
            e['code'] = base if used[base] == 1 else f'{base}.{used[base]}'
            if e['kind'] == 'item':
                e['conditional'] = bool(re.search(r'тохиолдол', e['title'], re.I))
                for j, p in enumerate(e['parts']):
                    p['code'] = f"{e['code']}/{j + 1}"
    return schools, tabs


KEYS = [
    (re.compile(r'зөвлөгөө', re.I), 'consultation'),
    (re.compile(r'интернет бүртгэл', re.I), 'school_application'),
    (re.compile(r'түвшин тогтоох', re.I), 'school_placement_test'),
    (re.compile(r'^TOPIK', re.I), 'topik'),
    (re.compile(r'IELTS', re.I), 'ielts_toefl'),
]
TYPES = {'string': 'string', 'number': 'number', 'date': 'date', 'date/time': 'datetime', 'select': 'select',
         'multiselect': 'multiselect', 'yes/no': 'yesno', 'link': 'link', 'money': 'money', 'file': 'file'}


# Numbers that are really identifiers. The sheet types most of them Number, which would drop passport letters, the +
# and leading 0 of phone numbers and the 0 at the start of a zip code, so they become strings with a format the
# backend checks (crm.FieldFormats). First match wins; the label is lower-cased.
FORMATS = [
    ('postal_code', lambda l: 'zip code' in l and 'хаяг болон' not in l),
    ('passport', lambda l: 'пасс' in l and 'дугаар' in l),
    ('arc', lambda l: 'цэнхэр үнэмлэх' in l and 'дугаар' in l and 'байгаа эсэх' not in l),
    ('bank_account', lambda l: 'банк' in l and 'дугаар' in l),
    ('phone', lambda l: 'утас' in l or ('холбо' in l and 'дугаар' in l)),
]


def field_format(label):
    low = label.lower()
    return next((f for f, test in FORMATS if test(low)), '')


def fclean(v):
    if v is None:
        return ''
    if isinstance(v, float) and v.is_integer():
        v = int(v)
    return re.sub(r'\s+', ' ', str(v).replace('\u00a0', ' ')).strip()



def sha(path):
    with open(path, 'rb') as fh:
        return hashlib.sha256(fh.read()).hexdigest()


def forms_from(src):
    ws = openpyxl.load_workbook(src, data_only=True)['Forms']
    blocks = []
    for rng in sorted(ws.merged_cells.ranges, key=lambda g: g.min_row):
        if rng.min_col == 1 and fclean(ws.cell(rng.min_row, 1).value):
            blocks.append((rng.min_row, rng.max_row, fclean(ws.cell(rng.min_row, 1).value)))
    # Blocks without a merged title (none today) would be missed: check every titled A cell is one of ours.
    titled = {r for r in range(1, ws.max_row + 1) if fclean(ws.cell(r, 1).value)}
    assert titled == {b[0] for b in blocks}, (titled, blocks)
    forms = collections.OrderedDict()
    anomalies = []
    for top, bottom, title in blocks:
        rows = {fclean(ws.cell(r, 2).value): r for r in range(top, bottom + 1) if fclean(ws.cell(r, 2).value)}
        rn, rt, rl, ro = rows['№'], rows['Төрөл'], rows['Бүртгэл'], rows['List талбарын задаргаа']
        key = next(k for rx, k in KEYS if rx.search(title))
        form = forms.setdefault(key, {'key': key, 'title': title, 'fields': []})
        labels = collections.Counter()
        last_numbered = 0
        for c in range(3, ws.max_column + 1):
            label = fclean(ws.cell(rl, c).value)
            number = fclean(ws.cell(rn, c).value)
            typ = fclean(ws.cell(rt, c).value)
            if not label:
                if number or typ:
                    anomalies.append({'where': f'Forms!{ws.cell(rn, c).coordinate}', 'what': f'{title}: № {number or "-"} has no field label'})
                continue
            opts = [fclean(ws.cell(r, c).value) for r in range(ro, bottom + 1)]
            opts = [o for o in opts if o]
            if typ.lower() not in TYPES:
                anomalies.append({'where': f'Forms!{ws.cell(rt, c).coordinate}', 'what': f'{label}: unknown type {typ!r}'})
            kind = TYPES.get(typ.lower(), 'string')
            if opts and kind not in ('select', 'multiselect', 'yesno'):
                anomalies.append({'where': f'Forms!{ws.cell(rt, c).coordinate}', 'what': f'{label}: {typ} field has options'})
            if kind in ('select', 'multiselect') and not opts:
                anomalies.append({'where': f'Forms!{ws.cell(rt, c).coordinate}', 'what': f'{label}: {typ} field lists no options'})
            if number.isdigit():
                if int(number) <= last_numbered:
                    anomalies.append({'where': f'Forms!{ws.cell(rn, c).coordinate}', 'what': f'{title}: № {number} after № {last_numbered}'})
                last_numbered = max(last_numbered, int(number))
            fmt = field_format(label)
            if fmt:
                if kind not in ('string', 'number'):
                    raise SystemExit(f'{title}: {label!r} looks like a {fmt} but is typed {typ}')
                if kind == 'number':
                    anomalies.append({'where': f'Forms!{ws.cell(rt, c).coordinate}', 'what': f'{title}: {label} is typed Number; stored as text ({fmt})'})
                kind = 'string'
            elif kind == 'number':
                # Every Number field today is an identifier or, once, an address. Keep none as numbers: a real
                # amount would be typed Money.
                anomalies.append({'where': f'Forms!{ws.cell(rt, c).coordinate}', 'what': f'{title}: {label} is typed Number; stored as text'})
                kind = 'string'
            labels[label] += 1
            form['fields'].append({'number': number, 'label': label, 'type': kind, 'sheet_type': typ, 'format': fmt, 'options': opts})
        for label, n in labels.items():
            if n > 1:
                anomalies.append({'where': f'Forms!row {rl}', 'what': f'{title}: label {label!r} appears {n} times'})
    for f in forms.values():
        used = collections.Counter()
        for i, fld in enumerate(f['fields']):
            fld['position'] = i + 1
            base = re.sub(r'[^\w]+', '-', fld['label'].lower(), flags=re.U).strip('-')[:48].strip('-') or 'field'
            used[base] += 1
            fld['code'] = base if used[base] == 1 else f'{base}-{used[base]}'
    return list(forms.values()), anomalies


def main():
    if len(sys.argv) != 4:
        raise SystemExit(__doc__)
    bach, mast, seoul = sys.argv[1:4]
    here = os.path.dirname(os.path.abspath(__file__))
    names = json.load(open(os.path.join(here, 'school-names.json'), encoding='utf-8'))['schools']
    by_sheet = {n['sheet'].lower().replace('’', "'"): n for n in names}
    anomalies = []
    lists = {}
    source = {}
    for path, degree in ((bach, 'ba'), (mast, 'ma')):
        schools, tabs = build(path, degree, anomalies)
        source[degree] = {'file': os.path.basename(path), 'sha256': sha(path), 'tabs': tabs, 'universities': len(schools)}
        out = collections.OrderedDict()
        for key, s in schools.items():
            n = by_sheet.get(key)
            if n is None:
                raise SystemExit(f'{degree}: no row in school-names.json for the tab name {s["sheet_name"]!r}')
            out[n['slug']] = {'sheet_name': s['sheet_name'], 'tabs': s['tabs'], 'entries': s['entries']}
        lists[degree] = out
    used = set(lists['ba']) | set(lists['ma'])
    unused = [n['slug'] for n in names if n['slug'] not in used]
    if unused:
        raise SystemExit(f'school-names.json rows with no tabs: {unused}')
    forms, form_anomalies = forms_from(seoul)
    source['forms'] = {'file': os.path.basename(seoul), 'sha256': sha(seoul), 'sheet': 'Forms'}
    data = {'source': source,
            'schools': [{k: n[k] for k in ('slug', 'name', 'name_ko', 'aliases')} | {'sheet_name': n['sheet']} for n in names],
            'lists': lists, 'forms': forms, 'anomalies': anomalies + form_anomalies}
    dest = os.path.join(here, '..', '..', 'backend', 'internal', 'modules', 'crm', 'data', 'requirements.json')
    with open(dest, 'w', encoding='utf-8') as fh:
        json.dump(data, fh, ensure_ascii=False, indent=1)
        fh.write('\n')
    for d in ('ba', 'ma'):
        items = sum(1 for s in lists[d].values() for e in s['entries'] if e['kind'] == 'item')
        print(f'{d}: {len(lists[d])} universities, {source[d]["tabs"]} tabs, {items} documents')
    print(f'{len(forms)} forms, {sum(len(f["fields"]) for f in forms)} fields; {len(data["anomalies"])} anomalies')


if __name__ == '__main__':
    main()
