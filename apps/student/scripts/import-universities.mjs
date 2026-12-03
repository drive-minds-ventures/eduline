#!/usr/bin/env node
/**
 * Imports the University Finder dataset (github.com/CyberioDev/University-Finder) into the app.
 *
 *   node scripts/import-universities.mjs [path/to/University-Finder]   (default: ../../University-Finder, the repo root)
 *
 * Writes (all generated — re-run instead of editing by hand):
 *   src/data/universities/index.json         list/filter summaries (small, loaded with the list)
 *   src/data/universities/details/<id>.json  overview, programs, tuition, scholarships, dorms per university
 *   src/data/universities/details/index.ts   lazy loader map (a detail file is only evaluated when opened)
 *   src/data/universities/fields.json        major/field descriptions (about, courses, careers)
 *   src/data/universities/images.ts          logo / banner require() maps
 *   assets/universities/{logos,banners}/     resized images (macOS `sips`)
 *
 * Until the backend serves this data, this script is the single source of truth for it.
 */
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const src = path.resolve(process.argv[2] ?? path.join(root, '..', '..', 'University-Finder'));
const html = fs.readFileSync(path.join(src, 'Korean_University_Finder.html'), 'utf8');

const m = html.match(/<script id="data" type="application\/json">([\s\S]*?)<\/script>/);
if (!m) throw new Error('Embedded data block not found');
const data = JSON.parse(m[1]);

const outDir = path.join(root, 'src/data/universities');
const detailDir = path.join(outDir, 'details');
fs.rmSync(detailDir, { recursive: true, force: true });
fs.mkdirSync(detailDir, { recursive: true });

const clean = (v) => (v == null || v === '' || v === '—' ? undefined : v);
const num = (v) => (typeof v === 'number' ? v : null);
const str = (v) => (v == null ? undefined : clean(String(v).trim()));
const ids = (id) => id.replace(/[^a-z0-9-]/gi, '-');

const summaries = [];
const loaders = [];

for (const u of data.universities) {
  const programs = u.programs.map((p, i) => ({
    id: `${u.id}~${i}`,
    college: str(p['College'] ?? p['College / Division']),
    name: str(p['Department / Major'] ?? p['Department / Programme']) ?? '',
    nameMn: str(p._mn),
    field: p._f || undefined,
    track: str(p['Track']),
    langs: p._lang ?? [],
    freshman: p._fr || undefined,
    transfer: p._tr || undefined,
    degrees: p._deg ?? [],
    selection: str(p['Interview / practical / portfolio']),
    selectionKind: p._sel || undefined,
    language: str(p['Language requirement (summary)']),
    tuition: num(p['Tuition per semester (KRW)']),
    tuitionText: typeof p['Tuition per semester (KRW)'] === 'string' ? str(p['Tuition per semester (KRW)']) : undefined,
    notes: str(p['Notes']),
  }));

  const overview = {};
  for (const [k, v] of Object.entries(u.overview)) {
    const s = str(v);
    if (s && !k.startsWith('Round ')) overview[k] = s;
  }

  const detail = {
    id: u.id,
    overview,
    programs,
    tuition: u.tuition.map((t) => ({
      group: str(t['Fee group']) ?? '',
      appliesTo: str(t['Departments in this group'] ?? t['Programmes in this group']),
      perSemester: num(t['Tuition per semester (KRW)']),
      oneTime: num(t['One-time fees 1st semester (KRW)']),
      basis: str(t['Basis year']),
      notes: str(t['Notes']),
    })),
    scholarships: u.scholarships.map((s) => ({
      type: str(s['Type']) ?? '',
      appliesTo: str(s['Applies to']),
      track: str(s['Track']),
      criterion: str(s['Criterion']),
      benefit: str(s['Benefit']) ?? '',
      when: str(s['When paid / how']),
      notes: str(s['Notes']),
      section: s._sec || 'other',
      period: str(s._perMn),
    })),
    dorms: u.dorms.map((d) => ({
      name: str(d['Dormitory']) ?? '',
      room: str(d['Room type']),
      fee: num(d['Fee per period (KRW)']),
      period: str(d['Period']),
      notes: str(d['Notes']),
    })),
  };

  const file = `${ids(u.id)}.json`;
  fs.writeFileSync(path.join(detailDir, file), JSON.stringify(detail));
  loaders.push(`  ${JSON.stringify(u.id)}: () => require('./${file}'),`);

  const L = u.lang;
  const searchParts = new Set();
  for (const p of programs) for (const s of [p.name, p.nameMn, p.college]) if (s) searchParts.add(s.toLowerCase());

  summaries.push({
    id: u.id,
    slug: u.slug,
    name: u.name,
    koreanName: str(u.overview['Korean name']),
    level: u.level,
    region: u.region,
    campus: str(u.overview['Campus / location']),
    intake: str(u.overview['Intake']),
    semesterStart: str(u.overview['Semester start']),
    rounds: u.rounds.map((r) => ({
      n: r.n,
      app: str(r.app),
      doc: str(r.doc),
      res: str(r.res),
      start: r.start ?? null,
      end: r.end ?? null,
      closed: !!r.closedNote,
      otherIntake: !!r.otherIntake,
    })),
    tuitionMin: u.tuitionMin ?? null,
    tuitionMax: u.tuitionMax ?? null,
    appFee: u.appFee ?? null,
    agencyFee: u.agencyFee ?? null,
    scholMax: u.scholMax ?? 0,
    fullScholarship: !!u.fullScholarship,
    womenOnly: !!u.womenOnly,
    interview: u.interview,
    english: !!u.english,
    topikNotRequired: !!u.topikNotRequired,
    dormMin: u.dormMin ?? null,
    hasDormFees: u.dorms.some((d) => typeof d['Fee per period (KRW)'] === 'number'),
    lang: {
      topik: L.topik ?? null,
      level: L.level ?? null,
      ielts: L.ielts ?? null,
      grad: L.grad || null,
      route: str(L.route) ?? null,
      noScore: !!L.noScore,
      topikNote: str(L.topikNote),
      levelNote: str(L.levelNote),
      ieltsNote: str(L.ieltsNote),
      gradNote: str(L.gradNote),
      atStart: !!L._start,
      ieltsSomePrograms: !!L._scopeSome,
    },
    fields: [...new Set(programs.map((p) => p.field).filter(Boolean))],
    programCount: programs.length,
    scholarshipCount: detail.scholarships.length,
    related: u.related ?? [],
    maps: (u.maps ?? []).map((x) => ({ label: x.l, url: x.u })),
    search: [...searchParts].join(' | '),
  });
}

fs.writeFileSync(path.join(outDir, 'index.json'), JSON.stringify({ generated: data.generated, universities: summaries }));
fs.writeFileSync(
  path.join(detailDir, 'index.ts'),
  `// GENERATED by scripts/import-universities.mjs — do not edit.\n// Each loader is evaluated on first use, so only opened universities are parsed.\nexport const detailLoaders: Record<string, () => unknown> = {\n${loaders.join('\n')}\n};\n`,
);

const fields = {};
for (const [k, f] of Object.entries(data.fields ?? {})) {
  fields[k] = { title: f.title, about: f.about, courses: f.courses ?? [], careers: f.careers ?? [], suits: f.suits, korea: f.korea, cat: f.cat ?? 'other' };
}
fs.writeFileSync(path.join(outDir, 'fields.json'), JSON.stringify(fields));

/* ── images ── */
const assetDir = path.join(root, 'assets/universities');
const slugs = [...new Set(summaries.map((u) => u.slug))];
const imageMaps = { logos: [], banners: [] };
for (const kind of ['logos', 'banners']) {
  const dir = path.join(assetDir, kind);
  fs.mkdirSync(dir, { recursive: true });
  for (const slug of slugs) {
    const input = ['png', 'jpg', 'jpeg', 'webp'].map((e) => path.join(src, 'images', kind, `${slug}.${e}`)).find((f) => fs.existsSync(f));
    if (!input) continue;
    const ext = kind === 'logos' ? 'png' : 'jpg';
    const out = path.join(dir, `${slug}.${ext}`);
    if (!fs.existsSync(out)) {
      const args = kind === 'logos' ? ['-Z', '192', input, '--out', out] : ['-Z', '1000', '-s', 'format', 'jpeg', '-s', 'formatOptions', '70', input, '--out', out];
      execFileSync('sips', args, { stdio: 'ignore' });
    }
    imageMaps[kind].push(`  ${JSON.stringify(slug)}: require('../../../assets/universities/${kind}/${slug}.${ext}'),`);
  }
}
fs.writeFileSync(
  path.join(outDir, 'images.ts'),
  `// GENERATED by scripts/import-universities.mjs — do not edit.\nexport const logos: Record<string, number> = {\n${imageMaps.logos.join('\n')}\n};\n\nexport const banners: Record<string, number> = {\n${imageMaps.banners.join('\n')}\n};\n`,
);

console.log(`${summaries.length} universities · ${summaries.reduce((a, u) => a + u.programCount, 0)} programs · ${imageMaps.logos.length} logos · ${imageMaps.banners.length} banners`);
