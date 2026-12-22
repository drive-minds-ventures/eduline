// "Make it yours", the Data tab: tables, lists, the calendar and the student card.
import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Eraser, ListChecks, Paintbrush } from 'lucide-react';
import { api } from '../../api';
import { useT } from '../../i18n';
import { useMe, usePortal, useTeam, type Me } from '../../lib';
import { datasetLabel, datasetsFor, presetsFor, type SheetConfig } from '../../sheet';
import { isColumnSet } from '../../sheetPanel';
import { OTHER_TOPIC, TOPICS } from '../../../shared/fieldmeta';
import type { Team } from '../../../shared/teams';
import { Group, More, Pick, Tiles, Toggle } from '../kit';
import { usePrefs } from '../store';
import { inOrder, obj } from '../../data/clean';
import { CARD_OPEN, fieldsKey, KeyFieldsModal, SECTIONS, useCard } from '../../data/cardMine';
import { CalendarControls, useMyCalendar } from '../../data/calendarMine';
import { ColourRulesModal } from '../../data/ColourRules';
import { cleanRules } from '../../data/rules';
import { lookOf, useSheetMine } from '../../data/sheetMine';
import { GridLook } from '../../data/SheetTools';
import { StudentsLookControls, useStudentsLook } from '../../data/Students';
import { TagManager } from '../../data/Marks';
import { useMarks } from '../../data/marks';
import { OrderList } from '../../data/OrderList';
import { useDT } from '../../data/text';

export function DataPanel() {
  const me = useMe().data;
  return me ? <Panel me={me} /> : null;
}

function Panel({ me }: { me: Me }) {
  const t = useDT();
  const [data, set] = usePrefs('data');
  const [team] = useTeam(me);
  const mine = useSheetMine(team?.id || '');
  const look = lookOf(mine.sheet);
  const card = useCard();
  const students = useStudentsLook();
  const calendar = useMyCalendar();
  const marks = useMarks();
  const datasets = team ? datasetsFor(team, me).filter((d) => !d.readOnly) : [];
  const [rules, setRules] = useState(false);
  const kept = Object.keys(obj(data.kept)).length + Object.keys(obj(mine.sheet.views)).length;
  const put = (p: Parameters<typeof mine.patch>[0]) => mine.patch(p);
  return (
    <>
      <Group title={t.rowLook}>
        <Toggle label={t.stripes} value={look.stripes} onChange={(v) => put(() => ({ stripes: v || undefined }))} />
        <Pick label={t.lines} value={look.lines} onChange={(v) => put(() => ({ lines: v === 'rows' ? undefined : v }))} options={(['rows', 'all', 'none'] as const).map((v) => ({ value: v, label: t.lineKinds[v] }))} />
        {datasets[0] && <div className="cz-line"><span className="cz-line-text">{t.rulesTitle}<small>{t.rulesShort}</small></span><button type="button" className="btn btn-sm" onClick={() => setRules(true)}><Paintbrush size={14} /> {t.rulesOpen}{cleanRules(data.rules).length > 0 && <span className="btn-n">{cleanRules(data.rules).length}</span>}</button></div>}
        {rules && datasets[0] && <ColourRulesModal me={me} dataset={datasets[0]} onClose={() => setRules(false)} />}
      </Group>

      <Group title={t.keepTitle}>
        <Toggle label={t.keep} hint={t.keepHint} value={data.keep !== false} onChange={(v) => set({ keep: v ? undefined : false })} />
        <div className="cz-line"><span className="cz-line-text"><small>{kept ? t.keptN(kept) : t.keptNone}</small></span>
          <button type="button" className="btn btn-sm" disabled={!kept} onClick={() => { set({ kept: undefined }); put(() => ({ views: undefined, last: undefined })); }}><Eraser size={14} /> {t.forgetAll}</button></div>
      </Group>

      <Group title={t.cardOpens}>
        <Tiles label={t.cardOpens} value={card.open} onChange={(v) => card.put({ open: v === 'narrow' ? undefined : v })}
          options={CARD_OPEN.map((v) => ({ value: v, label: t.openKinds[v], art: <span className={`open-art open-${v}`}><i /><b /></span> }))} />
      </Group>

      {team && datasets.length > 0 && <KeyGroup me={me} team={team} />}

      <More label={t.moreTables}>
        {team && <FirstView me={me} team={team} mine={mine} />}
        <GridLook sheet={mine.sheet} patch={mine.patch} />
      </More>
      <More label={t.moreStudents}><StudentsLookControls look={students} /></More>
      <More label={t.moreTags}><TagManager marks={marks} /></More>
      <More label={t.moreCalendar}><CalendarControls my={calendar} /></More>
      <More label={t.moreCard}><CardSections /></More>
    </>
  );
}

function KeyGroup({ me, team }: { me: Me; team: Team }) {
  const t = useDT();
  const { t: ui } = useT();
  const portal = usePortal().data;
  const card = useCard();
  const [et, setEt] = useState<number | null>(null);
  const datasets = datasetsFor(team, me).filter((d, i, a) => !d.readOnly && a.findIndex((x) => x.entityTypeId === d.entityTypeId) === i);
  return (
    <Group title={t.keyFields} hint={t.keyShort}>
      {datasets.map((d) => {
        const n = card.fieldsFor(fieldsKey(team.id, d.entityTypeId)).length;
        return <div key={d.id} className="cz-line"><span className="cz-line-text">{d.entityTypeId === 2 ? ui.datasetDeals : datasetLabel(portal, d, ui).replace(/^SPA · /, '')}<small>{n ? t.nFields(n) : t.keyNone}</small></span>
          <button type="button" className="btn btn-sm" onClick={() => setEt(d.entityTypeId)}><ListChecks size={14} /> {t.keyChoose}</button></div>;
      })}
      {et !== null && <KeyFieldsModal me={me} team={team.id} et={et} onClose={() => setEt(null)} />}
    </Group>
  );
}

function FirstView({ me, team, mine }: { me: Me; team: Team; mine: ReturnType<typeof useSheetMine> }) {
  const t = useDT();
  const { t: ui, lang } = useT();
  const portal = usePortal().data;
  const datasets = datasetsFor(team, me);
  const presets = presetsFor(team, portal, datasets).filter((p) => p.kind !== 'stage');
  const views = useQuery({ queryKey: ['views', team.id], queryFn: () => api.get<{ id: number; name: string; config: SheetConfig }[]>(`/api/views?team=${team.id}`) }).data || [];
  const sets = presets.filter(isColumnSet);
  const known = ['last', ...presets.map((p) => `preset:${p.id}`), ...views.map((v) => `view:${v.id}`), ...datasets.map((d) => `all:${d.id}`)];
  return (
    <label className="form-row"><span className="form-label">{t.firstView(team.name[lang])}</span>
      <select value={mine.open && known.includes(mine.open) ? mine.open : ''} onChange={(e) => mine.setOpen(e.target.value || undefined)}>
        <option value="">{t.usualView}</option><option value="last">{t.lastUsed}</option>
        {views.length > 0 && <optgroup label={ui.myViews}>{views.map((v) => <option key={v.id} value={`view:${v.id}`}>{v.name}</option>)}</optgroup>}
        <optgroup label={ui.presets}>{[...sets, ...presets.filter((p) => !sets.includes(p))].map((p) => <option key={p.id} value={`preset:${p.id}`}>{p.name[lang]}</option>)}</optgroup>
        <optgroup label={ui.allRows}>{datasets.map((d) => <option key={d.id} value={`all:${d.id}`}>{datasetLabel(portal, d, ui)}</option>)}</optgroup>
      </select>
    </label>
  );
}

function CardSections() {
  const t = useDT();
  const { lang } = useT();
  const card = useCard();
  const chosen = card.sections;
  const flip = (id: string) => card.put({ sections: chosen!.includes(id) ? chosen!.filter((x) => x !== id) : [...chosen!, id] });
  const sections = inOrder(SECTIONS.map((id) => ({ id: id as string, label: t.sections[id] })), card.order, (x) => x.id);
  const groups = inOrder([{ id: 'choices', label: t.groupChoices }, ...[...TOPICS, OTHER_TOPIC].filter((x) => x.id !== 'choice').map((x) => ({ id: x.id, label: x.name[lang] })), { id: 'lists', label: t.groupLists }], card.groups, (x) => x.id);
  return (
    <>
      <p className="cz-hint card-first">{t.cardFirst}</p>
      <Pick label={t.sectionsStart} value={chosen ? 'mine' : 'left'} onChange={(v) => card.put({ sections: v === 'mine' ? chosen || ['info'] : undefined })} options={[{ value: 'left', label: t.asLeft }, { value: 'mine', label: t.iChoose }]} />
      <div className="form-label">{t.sectionOrder}</div>
      <OrderList label={t.sectionOrder} items={sections} onChange={(order) => card.put({ order })}
        extra={chosen ? (id) => <label className="order-open"><input type="checkbox" checked={chosen.includes(id)} onChange={() => flip(id)} /> {t.startsOpen}</label> : undefined} />
      <div className="form-label">{t.groupOrder}</div>
      <OrderList label={t.groupOrder} items={groups} onChange={(g) => card.put({ groups: g })} />
    </>
  );
}
