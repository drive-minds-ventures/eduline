// What the search finds without asking the server: pages and the tabs inside them, settings, stages, sheet views, actions,
// schools, classes, people, guides. Only what the person's own menu and tabs already offer goes in, so the search never
// shows a page or setting they couldn't open; the lists come from the same calls as the screens that show them.
import { useMemo, useSyncExternalStore } from 'react';
import { useQuery } from '@tanstack/react-query';
import { BookOpen, CircleHelp, Clock, FileText, GraduationCap, House, Landmark, Layers, ListPlus, Phone, School, Settings, SlidersHorizontal, Table2, TabletSmartphone, UserPlus, type LucideIcon } from 'lucide-react';
import type { SchoolInfoRow } from '@eduline/api';
import type { AdminTrainingClass, Page } from '../shared/appapi';
import { hasJourney, teamFlow } from '../shared/flows';
import { editsAll } from '../shared/perms';
import { pipelineOf } from '../shared/portal';
import { TEAMS, type Team } from '../shared/teams';
import { nice } from '../shared/text';
import { api } from './api';
import { useAppAccess } from './components/AppPanel';
import type { PreviewItem } from './components/FilePreviewModal';
import { homePath, homeViews } from './components/HomeTop';
import { useNewStudentOptions } from './components/NewStudent';
import { pageToursFor, tourCtx, toursFor } from './components/Tour';
import { useMode } from './components/ui';
import { useAppT } from './appText';
import { useAutomationText } from './automationText';
import { useClockMe } from './clock';
import { useClockT } from './clockText';
import { useFinMe } from './finance';
import { useFin } from './financeText';
import { useFormLinksText } from './formLinksText';
import { useT, type Lang } from './i18n';
import { useKtMe } from './kt';
import { useKtT } from './ktText';
import { homeFor, usePortal, type Me } from './lib';
import { useMessageText } from './messageText';
import type { PageItem } from './pages';
import { usePrices } from './pricesText';
import { inLang, useOrgSettings } from './rules';
import { useRulesText } from './rulesText';
import { tabsFor as financeTabs } from './screens/Finance';
import { ktTabs } from './screens/Kt';
import { TRAINING_DEAL_STAGES, trainingPerms } from './screens/trainingHelpers';
import { field, words, type Field } from './searchMatch';
import { PAGE_WORDS, SAME, useSearchT, type GroupId } from './searchText';
import { datasetsFor, presetsFor, tabsFor as sheetTabs } from './sheet';
import { GUIDE, guidePartsFor, guideTitle } from './staffGuide';
import { useStageMapsText } from './stageMapsText';
import { useTeamPeople } from './teamChat';
import { useTourT } from './tourText';
import { useTrainingT } from './trainingText';
import { useUX } from './uxText';

/** What choosing something does. Plain data, so what was opened can be remembered. */
export type Go =
  | { to: string }
  | { record: [entityTypeId: number, id: number] }
  | { academyStudent: string; classId?: string }
  | { academyClass: string }
  | { person: string }
  | { file: PreviewItem }
  | { run: 'new-student' | 'new-task' }
  | { tour: string };

export interface Hit {
  id: string;
  group: GroupId;
  title: string;
  sub?: string;
  /** The stage's badge at the end of the line */
  stageId?: string;
  go: Go;
}
/** A thing the search knows by itself: also found by its other words. */
export interface CatalogItem extends Hit { icon?: LucideIcon; fields: Field[] }

/* ───────────── The person's menu, for the search page too ───────────── */

export interface Menu { me: Me; team?: Team; pages: PageItem[]; training: boolean }
let menu: Menu | null = null;
const heard = new Set<() => void>();
/** The top bar's search has the menu from Layout (usePages may run only once); the search page reads it here. */
export function shareMenu(next: Menu | null) { menu = next; heard.forEach((f) => f()); }
export const useMenu = () => useSyncExternalStore((f) => { heard.add(f); return () => { heard.delete(f); }; }, () => menu, () => menu);

/* ───────────── Words ───────────── */

const SAME_WORDS = SAME.map((group) => ({ all: group.join(' '), terms: group.map((x) => words(x)) }));
/** The other names of whatever these words speak of. */
export function alike(text: string): string {
  const has = words(text);
  return SAME_WORDS.filter((g) => g.terms.some((term) => term.every((x) => has.some((y) => y === x || (x.length >= 4 && y.startsWith(x)))))).map((g) => g.all).join(' ');
}
/** Found by its name first, then by other names, then by what is written under it. */
export const fieldsOf = (title: string, also = '', sub = ''): Field[] => [field(title), field(`${also} ${alike(`${title} ${also}`)}`, 0.9), field(sub, 0.7)];

/** The parts of the staff guide a person can jump to: its headings and the bold beginnings of its points. */
export function guideEntries(part: string): { title: string; body: string }[] {
  const out: { title: string; body: string }[] = [];
  for (const block of (GUIDE[part] ?? '').split(/\n(?=[-#] |\d+\. |\n)/)) {
    const m = /^\s*(?:#{2,3}\s+(.+)|(?:[-*]|\d+\.)\s+\*\*(.+?)\*\*)/.exec(block);
    const title = (m?.[1] ?? m?.[2])?.replace(/[*`]/g, '').replace(/[.:]$/, '').trim();
    if (title) out.push({ title, body: block.slice(m![0].length).replace(/[*`#\n]+/g, ' ').trim() });
  }
  return out;
}

/** Someone who works only for KT isn't Eduline's staff: no schools, no colleagues' list. */
const outsider = (me: Me) => me.persona.role !== 'admin' && me.persona.teams.length > 0 && me.persona.teams.every((x) => x === 'kt');

/* ───────────── The catalog ───────────── */

/** Everything this person can jump to. on: the search has been used, so the lists may be asked for. */
export function useCatalog(m: Menu | null, on: boolean): CatalogItem[] {
  const { t, lang } = useT();
  const s = useSearchT(); const ux = useUX(); const f = useFin(); const k = useKtT(); const a = useAppT(); const c = useClockT(); const tr = useTrainingT(); const tt = useTourT();
  const rules = useRulesText(); const prices = usePrices(); const stagesT = useStageMapsText(); const auto = useAutomationText(); const forms = useFormLinksText(); const old = useMessageText().old;
  const advanced = useMode().mode === 'advanced';
  const has = (id: string) => !!m?.pages.some((p) => p.id === id);
  const ktOnly = !m || outsider(m.me);
  const portal = usePortal().data;
  const access = useAppAccess().data;
  const finMe = useFinMe().data;
  const ktMe = useKtMe(on && has('kt')).data;
  const clock = useClockMe(on && !m?.me.persona.viewAs).data;
  const settings = useOrgSettings().data;
  const people = useTeamPeople(on && !!m && !m.me.persona.viewAs && !ktOnly).data;
  const schools = useQuery({ queryKey: ['school-info', 'list'], enabled: on && !ktOnly, staleTime: 5 * 60_000, queryFn: () => api.get<{ schools: SchoolInfoRow[] }>('/api/app/school-info') }).data?.schools;
  const classes = useQuery({ queryKey: ['training', 'classes'], enabled: on && !!m?.training, queryFn: () => api.get<Page<AdminTrainingClass>>('/api/app/training/classes') }).data?.items;
  const adds = useNewStudentOptions(m?.me, on && !ktOnly && !!m?.team).data;

  return useMemo(() => {
    const out: CatalogItem[] = [];
    if (!m) return out;
    const { me, team, pages } = m;
    const add = (id: string, group: GroupId, title: string, go: Go, x: { sub?: string; icon?: LucideIcon; also?: string } = {}) => {
      if (title && !out.some((y) => y.id === id)) out.push({ id, group, title, sub: x.sub, icon: x.icon, go, fields: fieldsOf(title, `${PAGE_WORDS[id] ?? ''} ${x.also ?? ''}`, x.sub) });
    };
    const name = (id: string) => pages.find((p) => p.id === id)?.label ?? '';
    const tab = (id: string, page: string, title: string, to: string, icon: LucideIcon, sub = name(page)) => add(id, 'pages', title, { to }, { sub, icon });

    for (const p of pages) add(`page:${p.id}`, 'pages', p.label, { to: p.to }, { icon: p.icon, sub: p.where || (p.sub ?? (p.hint === p.label ? undefined : p.hint)) });

    // The views of the home page have no line of their own on the menu
    const views = homeViews(me, team);
    if (views.length > 1) for (const v of views) add(`home:${v}`, 'pages', v === 'company' ? ux.homeCompany : v === 'mine' ? t.myWork : homeFor(me, team) === 'manager' && team ? team.name[lang] : t.myWork, { to: homePath(v, views) }, { sub: ux.home, icon: House });

    if (has('finance') && finMe) for (const x of financeTabs(finMe, advanced)) tab(`finance:${x}`, 'finance', x === 'qpay' ? f.invoiceTitle : f.tabs[x], `/finance/${x}`, Landmark);
    if (has('kt') && ktMe) for (const x of ktTabs(ktMe)) tab(`kt:${x}`, 'kt', k.tabs[x], `/kt/${x}`, Phone);
    if (has('app') && access) for (const x of ['users', 'chat', 'posts', 'announce', 'schools', 'groups'] as const) if (x === 'chat' ? access.chatInbox : access[x]) tab(`app:${x}`, 'app', a.tabs[x], `/app/${x}`, TabletSmartphone);
    if (clock && (clock.on ? clock.canClock || clock.team : clock.admin)) {
      for (const x of ['mine', 'team', 'places'] as const) if (x === 'mine' || (x === 'team' ? clock.team : clock.admin)) tab(`hours:${x}`, '', c.tabs[x], `/hours/${x}`, Clock, c.nav);
    }
    const setup = has('curriculum') ? ['curriculum', '/curriculum'] : has('training') ? ['training', '/training/setup'] : null;
    if (m.training && setup) {
      const manages = trainingPerms(me).canManage;
      if (setup[0] === 'training') { tab('training:classes', 'training', tr.tabs.classes, '/training/classes', GraduationCap); tab('training:setup', 'training', tr.tabs.setup, '/training/setup', GraduationCap); }
      tab('training:placement', setup[0], tr.tabs.placementTest, `${setup[1]}?sub=placement-test`, GraduationCap);
      if (manages) tab('training:schedules', setup[0], tr.tabs.schedules, `${setup[1]}?sub=schedules`, GraduationCap);
    }

    // Settings: the tabs, then every setting by its name
    if (has('settings')) {
      const admin = me.actual.role === 'admin';
      const at = (id: string, title: string, path = `/${id}`) => tab(`settings:${id}`, 'settings', title, `/settings${path}`, Settings);
      if (admin) {
        at('view-as', t.viewAs, ''); at('test', t.testStudents); at('staff', t.staff); at('rules', rules.nav); at('approvals', rules.approvals); at('prices', prices.nav); at('training', tr.nav);
        at('stages', stagesT.nav); at('automation', auto.nav); at('form-links', forms.nav); at('old-documents', old.nav); at('log', t.log); at('health', t.health);
      } else if (editsAll(me.persona)) { at('rules', rules.nav, ''); at('approvals', rules.approvals); }
      const groups = new Map((settings?.groups ?? []).map((g) => [g.id, g]));
      for (const x of settings?.items ?? []) {
        const group = groups.get(x.group);
        if (!group) continue;
        const title = inLang(x.label, lang);
        out.push({
          id: `setting:${x.key}`, group: 'settings', title, icon: SlidersHorizontal, sub: inLang(group.label, lang),
          go: { to: `/settings/rules?group=${encodeURIComponent(x.group)}&show=${encodeURIComponent(x.key)}` },
          fields: [...fieldsOf(title, `${x.label.mn} ${x.label.en} ${x.label.ko}`, inLang(group.label, lang)), field(`${group.label.mn} ${group.label.en} ${group.label.ko}`, 0.7), field(`${x.hint.mn} ${x.hint.en} ${x.hint.ko}`, 0.6)],
        });
      }
    }

    // The team's stages open their list; the sheet's views open in the sheet
    if (team?.id === 'surgalt') { // its two lists are the academy's own, not the pipelines'
      if (m.training && has('deal')) for (const st of TRAINING_DEAL_STAGES) add(`stage:${st}`, 'stages', tr.ws.deals.stages[st], { to: `/flow/deal?stage=${st}` }, { icon: Layers, sub: name('deal') });
    } else if (team && portal && hasJourney(team) && has('deal')) {
      const flow = teamFlow(team);
      const list = [...flow.dealCats.map((cat) => [2, cat] as const), ...(flow.spa?.categoryIds ?? []).map((cat) => [flow.spa!.entityTypeId, cat] as const)];
      for (const [et, cat] of list) for (const st of pipelineOf(portal, et, cat)?.stages ?? []) {
        if (st.semantics === 'process') add(`stage:${st.id}`, 'stages', nice(st.name), { to: `/flow/${et === 2 ? 'deal' : 'spa'}?stage=${encodeURIComponent(st.id)}` }, { icon: Layers, sub: et === 2 ? s.before : s.after });
      }
    }
    if (team && has('sheet') && team.id !== 'surgalt') {
      const sets = datasetsFor(team, me);
      const tabs = sheetTabs(team, sets);
      for (const p of [...tabs, ...presetsFor(team, portal, sets)]) {
        if (p.kind === 'stage') continue; // the stage's own list is above
        if (p.kind !== 'tab' && tabs.some((x) => x.name[lang] === p.name[lang])) continue; // the tab has more
        const queue = p.id.startsWith('q-') && p.id !== 'q-long';
        add(`sheet:${p.id}`, queue ? 'stages' : 'pages', p.name[lang], { to: `/sheet?view=${encodeURIComponent(p.id)}` }, { icon: Table2, sub: [s.sheet, p.group].filter(Boolean).join(' · '), also: `${p.name.mn} ${p.name.en} ${p.name.ko}` });
      }
    }

    // What can be started from here
    if (adds?.programmes.length) add('new-student', 'actions', s.newStudent, { run: 'new-student' }, { icon: UserPlus, also: 'шинэ сурагч нэмэх бүртгэх new student add register 새 학생 등록' });
    if (has('tasks')) add('new-task', 'actions', s.newTask, { run: 'new-task' }, { icon: ListPlus, also: 'шинэ даалгавар нэмэх өгөх new task add give 새 업무 추가' });

    for (const x of schools ?? []) add(`school:${x.id}`, 'schools', x.name, { to: `/schools/${x.id}` }, { icon: School, sub: x.teams.map((id) => teamName(id, lang)).join(', ') });
    const perms = trainingPerms(me);
    for (const x of classes ?? []) if (perms.canViewAll || x.isMine || !x.teacherId) add(`class:${x.id}`, 'classes', x.name, { academyClass: x.id }, { icon: GraduationCap, sub: [x.levelCode, x.teacherName].filter(Boolean).join(' · ') });
    for (const x of people ?? []) add(`person:${x.id}`, 'people', x.name, { person: x.id }, { sub: x.teams.map((id) => teamName(id, lang)).join(', ') || s.chatWith });

    // Help: the staff guide's parts and points, and the tours
    for (const part of [...new Set([...guidePartsFor(team?.id, me.persona.role), ...Object.keys(GUIDE)])]) {
      const at = `/help?part=${encodeURIComponent(part)}`;
      add(`guide:${part}`, 'help', guideTitle(part), { to: at }, { icon: BookOpen, sub: s.guide });
      guideEntries(part).forEach((x, i) => {
        out.push({ id: `guide:${part}:${i}`, group: 'help', title: x.title, sub: guideTitle(part), icon: FileText, go: { to: `${at}&show=${encodeURIComponent(x.title)}` }, fields: [...fieldsOf(x.title, '', guideTitle(part)), field(x.body, 0.6)] });
      });
    }
    if (on) {
      const ctx = tourCtx(me, team);
      for (const x of [...toursFor(ctx), ...pageToursFor(ctx)]) {
        const words = tt.tours[x.id];
        if (words) add(`tour:${x.id}`, 'help', words.title, { tour: x.id }, { icon: CircleHelp, sub: s.tour, also: words.summary });
      }
    }
    return out;
  // The words follow the language; everything else is data
  }, [m, on, lang, advanced, portal, access, finMe, ktMe, clock, settings, people, schools, classes, adds]); // eslint-disable-line react-hooks/exhaustive-deps
}

const teamName = (id: string, lang: Lang) => TEAMS.find((x) => x.id === id)?.name[lang] ?? id;
