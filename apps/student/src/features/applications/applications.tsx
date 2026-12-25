import type { Application, ApplicationPart, ApplicationTrack, StudentNotice } from '@eduline/api';
import { router } from 'expo-router';
import { Check, ChevronDown, ChevronUp, FileWarning } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import type { User } from '@/data/types';
import { useContractOnFocus } from '@/features/contract/contract';
import { useDocumentBox, useDocumentBoxOnFocus } from '@/features/documents/box';
import { metaFor } from '@/lib/known';
import { useGet, useReloadOnFocus } from '@/lib/useGet';
import { useSession } from '@/state/session';
import { palette } from '@/theme';
import { Button, Card, Icon, IconTile, JourneyTimeline, Tag, Text, type StepState, type TagTone, type TimelineStep } from '@/ui';

/**
 * After the contract: the smart-process pipelines as milestones (Сургууль → Виз → Солонгос явах …) and, per
 * university, where the application stands (GET /v1/applications, backend crm/applications.go). The backend
 * already says it in plain words; staff stage names never reach the app.
 */
export type Applications = { linked: boolean; tracks: ApplicationTrack[]; notices?: StudentNotice[] };
export type { Application, ApplicationTrack };

export function useApplications(user: User | null) {
  const { data, loading, reload, refreshing } = useGet<Applications>(user?.account ? '/v1/applications' : null);
  useReloadOnFocus(reload);
  useDocumentBoxOnFocus(user); // the "N documents missing" on each school
  return { tracks: data?.tracks ?? [], notices: data?.notices ?? [], loading, reload, refreshing };
}

const failed = (a: Application) => a.outcome === 'not_chosen' || a.outcome === 'rejected' || a.outcome === 'stopped';

/** Every application on the track was turned down or stopped: nothing is in progress until staff open another. */
export const trackEnded = (t: ApplicationTrack) => !t.finished && t.applications.length > 0 && t.applications.every(failed);

/** The current milestone ended well, and the record of the next one isn't made yet. */
function milestoneDone(t: ApplicationTrack) {
  const here = t.applications.filter((a) => !failed(a) && a.milestone === t.current);
  return here.length > 0 && here.every((a) => a.outcome === 'chosen' || a.outcome === 'done');
}

/** The track's milestone in progress, 1-based; one past the last when the track is finished. */
export function trackStep(t: ApplicationTrack) {
  if (t.finished) return t.milestones.length + 1;
  return Math.min(Math.max(t.current, 0) + (milestoneDone(t) ? 1 : 0), t.milestones.length - 1) + 1;
}

/** The milestone in progress; null when nothing is (finished, or every application ended). */
export const currentMilestone = (t: ApplicationTrack) => (t.finished || trackEnded(t) ? null : t.milestones[trackStep(t) - 1]);

/** What Home, Үйл явц and the parent's screens all show: the step the student is at, of how many, and how many are done. */
export function trackProgress(t: ApplicationTrack) {
  const total = t.milestones.length;
  return { step: Math.min(trackStep(t), total), done: t.finished ? total : trackStep(t) - 1, total };
}

/** Schools are settled: Home stops offering more to pick. Not when every application ended: then it starts again. */
export const schoolsSettled = (tracks: ApplicationTrack[]) => tracks.some((t) => !trackEnded(t));

const isVisa = (key: string | undefined) => key === 'visa';

/** What to say at each phase after the contract, by milestone key. A phase added later gets the first line. */
const PHASE_CHEER: Record<string, { title: string; body: string }> = {
  school: { title: 'Гэрээ байгуулсан!', body: 'Одоо сургуульдаа элсэх хүртэл хамтдаа.' },
  visa: { title: 'Сургуультай боллоо!', body: 'Одоо визээ аваад, явахдаа бэлдэнэ.' },
  enroll: { title: 'Сургуулиа сонголоо!', body: 'Төлбөр, визийн ангиллаа өөрчлөхөд л боллоо.' },
  travel: { title: 'Виз гарлаа!', body: 'Одоо Солонгос руу явах бэлтгэлээ хангая.' },
  korea: { title: 'Солонгост тавтай морил!', body: 'Сурах хугацаанд тань ч бид хажууд тань байна.' },
};

/** The line above the journey after the contract: the phase, over without a result, or all done. */
export function afterContractCheer(tracks: ApplicationTrack[]) {
  if (tracks.every((t) => t.finished)) {
    // The visa is the last step we can show (university from Mongolia): the flight is still ahead of them.
    const t = tracks[0];
    if (isVisa(t.milestones[t.milestones.length - 1]?.key))
      return { title: 'Виз гарлаа!', body: 'Нислэгийн талаар зөвлөхөөсөө асуугаарай.' };
    return { title: 'Бүх шат дууслаа!', body: 'Эдүлайнтай хамт явсанд баярлалаа.' };
  }
  if (tracks.every((t) => t.finished || trackEnded(t))) return { title: 'Өргөдлийн хариу гарлаа', body: ENDED_NEXT };
  const now = tracks.map(currentMilestone).find((m) => !!m);
  return metaFor(PHASE_CHEER, now?.key ?? 'school', PHASE_CHEER.school);
}

const ENDED_NEXT = 'Дараагийн алхмаа зөвлөхтэйгөө ярилцаарай.';

/** The visa was refused: the school's yes still stands, so it must not read as the school's no. */
const VISA_REFUSED_NEXT =
  'Энэ бол визийн хариу, сургуульд тань тэнцээгүй гэсэн үг биш. Татгалзсан шалтгаан, дахин мэдүүлэх боломж, дараагийн элсэлтийн талаар зөвлөхтэйгөө ярилцаарай.';

/** Documents of these records still to send: lines of their box groups with no tick and no file. */
function useMissingDocs(items: string[]) {
  const box = useDocumentBox((s) => s.data);
  let n = 0;
  for (const g of box?.groups ?? []) {
    if (g.later || !items.includes(g.id)) continue;
    n += g.items.filter((l) => !l.received && l.files.length === 0 && !l.optional).length;
  }
  return n;
}

function statusTag(a: Pick<Application, 'outcome' | 'waitingOn'>, forParent: boolean, visa = false): { label: string; tone: TagTone } {
  switch (a.outcome) {
    case 'accepted':
      return { label: 'Тэнцсэн 🎉', tone: 'success' };
    case 'chosen':
    case 'done':
      return { label: 'Амжилттай', tone: 'success' };
    case 'not_chosen':
      return { label: 'Өөр сургууль', tone: 'neutral' };
    case 'rejected':
      return { label: visa ? 'Виз татгалзсан' : 'Тэнцээгүй', tone: 'neutral' };
    case 'stopped':
      return { label: 'Зогссон', tone: 'neutral' };
  }
  if (a.waitingOn === 'you') return { label: forParent ? 'Хүүхдийн ээлж' : 'Таны ээлж', tone: 'warning' };
  if (a.waitingOn === 'them') return { label: 'Хариу хүлээж байна', tone: 'info' };
  return { label: 'Eduline ажиллаж байна', tone: 'info' };
}

function StepDots({ index, total }: { index: number; total: number }) {
  const reached = index < 0 ? total : index + 1;
  return (
    <View style={styles.dots} accessibilityLabel={`${total} алхмаас ${reached}`}>
      {Array.from({ length: total }, (_, i) => (
        <View key={i} style={[styles.dot, { backgroundColor: i < reached ? palette.forest : palette.line }]} />
      ))}
    </View>
  );
}

/** One university's application: its step, a few dots for how far it got, and what to do. */
export function ApplicationRow({ a, title, track, forParent = false }: { a: Application; title: string; track: ApplicationTrack; forParent?: boolean }) {
  const missing = useMissingDocs(a.items);
  const tag = statusTag(a, forParent, isVisa(track.milestones[a.milestone]?.key));
  const muted = failed(a);
  // Only when the box has lines for this school: some stages ask for papers Bitrix24 has no checklist for.
  const pay = !forParent && a.action === 'pay' && !muted;
  // The online registration waits for the forms on the same page, whatever papers are missing.
  const forms = !forParent && a.action === 'documents' && a.waitingOn === 'you';
  const toDocs = (missing > 0 || forms) && !muted && !pay;
  if (a.parts?.length) return <SideBySideRow a={a} parts={a.parts} title={title} forParent={forParent} />;
  return (
    <Pressable
      accessibilityRole={toDocs || pay ? 'button' : undefined}
      disabled={!toDocs && !pay}
      onPress={() => router.push(pay ? '/payments' : '/documents')}
      style={({ pressed }) => [styles.row, pressed && { opacity: 0.85 }]}>
      <View style={styles.rowHead}>
        <Text variant="bodyLgStrong" color={muted ? 'textMuted' : 'primary'} style={{ flex: 1 }} numberOfLines={1}>
          {title}
        </Text>
        <Tag label={tag.label} tone={tag.tone} size="sm" />
      </View>
      {!muted && a.stepTotal > 0 && <StepDots index={a.stepIndex} total={a.stepTotal} />}
      <Text variant="caption" color="textMuted">
        {a.step}
      </Text>
      {!muted && <Details a={a} />}
      {pay && <Text variant="bodyLgStrong" color="primary">Төлбөр харах ›</Text>}
      {toDocs && <DocsLink missing={missing} />}
    </Pressable>
  );
}

/** The registration number and the interview, exam and result dates, as staff filled them in. */
function Details({ a }: { a: Application }) {
  return a.details?.map((d) => (
    <Text key={d.label} variant="small" color="primary">
      {d.label}: {d.value}
    </Text>
  ));
}

/**
 * University from Korea: a school's two records run at once, Mongolia's papers and the application. Each says its own
 * step and whose turn it is, so "papers complete" on one never hides what is still to do on the other.
 */
function SideBySideRow({ a, parts, title, forParent }: { a: Application; parts: ApplicationPart[]; title: string; forParent: boolean }) {
  // The school's yes comes first; else Mongolia's papers, as they start first.
  const good = (p: ApplicationPart) => Number(p.outcome === 'accepted' || p.outcome === 'chosen');
  const news = [...parts].sort((x, y) => good(y) - good(x));
  return (
    <View style={[styles.row, { gap: 10 }]}>
      <View style={styles.rowHead}>
        <Text variant="bodyLgStrong" color="primary" style={{ flex: 1 }} numberOfLines={1}>
          {title}
        </Text>
      </View>
      {news.map((p) => (
        <PartLine key={p.key} p={p} forParent={forParent} />
      ))}
      <Details a={a} />
    </View>
  );
}

function PartLine({ p, forParent }: { p: ApplicationPart; forParent: boolean }) {
  const missing = useMissingDocs([p.key]);
  const mine = p.waitingOn === 'you';
  const toDocs = !forParent && mine && p.action === 'documents';
  const tag = p.outcome === 'done' ? { label: 'Дууссан', tone: 'success' as const } : statusTag(p, forParent);
  return (
    <Pressable
      accessibilityRole={toDocs ? 'button' : undefined}
      disabled={!toDocs}
      onPress={() => router.push('/documents')}
      style={({ pressed }) => [styles.part, pressed && { opacity: 0.85 }]}>
      <View style={styles.rowHead}>
        <Text variant="captionStrong" color="primary" style={{ flex: 1 }}>
          {p.title}
        </Text>
        <Tag label={tag.label} tone={tag.tone} size="sm" />
      </View>
      <Text variant="caption" color="textMuted">
        {p.step}
      </Text>
      {toDocs && <DocsLink missing={missing} />}
    </Pressable>
  );
}

function DocsLink({ missing }: { missing: number }) {
  return (
    <View style={styles.docs}>
      <Icon icon={FileWarning} size={14} color={palette.amberText} />
      <Text variant="small" color={palette.amberText} style={{ flex: 1 }}>
        {missing > 0 ? `${missing} бичиг баримт илгээх ›` : 'Материал ба анкет нээх ›'}
      </Text>
    </View>
  );
}

const schoolTitle = (a: Application, track: ApplicationTrack) => a.school ?? track.title;

function milestoneState(track: ApplicationTrack, i: number): StepState {
  if (track.finished || i < track.current) return 'done';
  if (i === track.current) return milestoneDone(track) ? 'done' : 'now';
  return i === track.current + 1 ? 'next' : 'locked';
}

/** A track's milestones; the current one lists its schools, done ones name the school that went on. */
export function TrackTimeline({ track, forParent }: { track: ApplicationTrack; forParent?: boolean }) {
  const [othersOpen, setOthersOpen] = useState(false);
  const active = track.applications.filter((a) => !failed(a));
  const others = track.applications.filter(failed);
  const ended = trackEnded(track);
  const steps: TimelineStep[] = track.milestones.map((m, i) => {
    // Nothing is under way on a track that ended, so no step says "now".
    const at = milestoneState(track, i);
    const state = ended && at !== 'done' ? 'locked' : at;
    const here = active.filter((a) => a.milestone === i);
    const passed = active.filter((a) => a.milestone > i || (state === 'done' && a.milestone === i));
    let description = '';
    // One application: its card below says the step.
    if (state === 'now') description = here.length > 1 ? `${here.length} сургуульд өргөдөл явж байна` : '';
    else if (state === 'done') description = passed.map((a) => a.school).filter(Boolean).join(', ') || 'Дууссан';
    else if (ended) description = '';
    else description = i === track.current + 1 ? 'Дараагийн шат' : `${i}-р шатны дараа`;
    return {
      n: i + 1,
      title: m.title,
      description,
      state,
      children:
        state === 'now' && here.length > 0 ? (
          <View style={{ gap: 8, marginTop: 4 }}>
            {here.map((a) => (
              <ApplicationRow key={a.key} a={a} track={track} title={schoolTitle(a, track)} forParent={forParent} />
            ))}
          </View>
        ) : undefined,
    };
  });
  return (
    <View style={{ gap: 12 }}>
      {ended && <EndedCard track={track} forParent={forParent} />}
      <JourneyTimeline steps={steps} />
      {!ended && others.length > 0 && (
        <Card padding={14} style={{ gap: 8 }}>
          <Pressable accessibilityRole="button" onPress={() => setOthersOpen((o) => !o)} style={styles.rowHead}>
            <Text variant="bodyStrong" color="textMuted" style={{ flex: 1 }}>
              Бусад өргөдөл ({others.length})
            </Text>
            <Icon icon={othersOpen ? ChevronUp : ChevronDown} size={18} color="textMuted" />
          </Pressable>
          {othersOpen && others.map((a) => <ApplicationRow key={a.key} a={a} track={track} title={schoolTitle(a, track)} forParent={forParent} />)}
        </Card>
      )}
    </View>
  );
}

/** Every application ended (turned down, or the student stopped): says so in the open, with who to ask next. */
function EndedCard({ track, forParent }: { track: ApplicationTrack; forParent?: boolean }) {
  const visaRefused = track.applications.some((a) => a.outcome === 'rejected' && isVisa(track.milestones[a.milestone]?.key));
  return (
    <Card padding={14} style={{ gap: 10 }}>
      <Text variant="bodyLgStrong" color="primary">
        Өргөдлийн хариу
      </Text>
      {track.applications.map((a) => (
        <ApplicationRow key={a.key} a={a} track={track} title={schoolTitle(a, track)} forParent={forParent} />
      ))}
      {!forParent && (
        <>
          <Text variant="body" color="textMuted">
            {visaRefused ? VISA_REFUSED_NEXT : ENDED_NEXT}
          </Text>
          <Button label="Зөвлөхөөс асуух" variant="outline" size="sm" onPress={() => router.navigate('/chat')} />
        </>
      )}
    </Card>
  );
}

/** Home: the same card, for each track that ended. */
export function EndedCards({ tracks }: { tracks: ApplicationTrack[] }) {
  return tracks.filter(trackEnded).map((t) => <EndedCard key={t.process} track={t} />);
}

/** Journey tab after the contract: the contract step done, then each track's milestones. Also the parent's Явц tab. */
export function AfterContractJourney({ tracks, forParent }: { tracks: ApplicationTrack[]; forParent?: boolean }) {
  const user = useSession((s) => s.user);
  // Only a contract signed in the app can be read there; one signed on paper has nothing to open.
  const readable = useContractOnFocus(forParent ? null : user).data?.status === 'signed';
  return (
    <View style={{ gap: 16 }}>
      <Card
        padding={14}
        style={styles.contractDone}
        onPress={readable ? () => router.push('/contract') : undefined}
        accessibilityLabel={readable ? 'Гэрээ байгуулсан, гэрээгээ үзэх' : undefined}>
        <View style={styles.check}>
          <Icon icon={Check} size={16} color={palette.navy} strokeWidth={3} />
        </View>
        <Text variant="bodyStrong" color="primary" style={{ flex: 1 }}>
          Гэрээ байгуулсан
        </Text>
        <View>
          <Tag label={readable ? 'Үзэх' : 'Дууссан'} tone="success" size="sm" />
        </View>
      </Card>
      {tracks.map((t) => (
        <View key={t.process} style={{ gap: 10 }}>
          {tracks.length > 1 && <Text variant="h3">{t.title}</Text>}
          <TrackTimeline track={t} forParent={forParent} />
        </View>
      ))}
    </View>
  );
}

/** What the student should know that isn't a step of the journey (the Korean number's fee). The consultant answers. */
export function NoticeCards({ notices }: { notices: StudentNotice[] }) {
  return notices.map((n) => (
    <Card key={n.key} padding={14} style={{ gap: 10 }}>
      <Text variant="bodyLgStrong" color="primary">
        {n.title}
      </Text>
      <Text variant="body" color="textMuted">
        {n.text}
      </Text>
      <Button label="Зөвлөхөөс асуух" size="sm" variant="outline" onPress={() => router.push('/chat')} />
    </Card>
  ));
}

/** Home: what the student has to do now, across every university. Hidden when nothing is. */
export function YourTurnCard({ tracks }: { tracks: ApplicationTrack[] }) {
  const mine = tracks.flatMap((t) => t.applications.filter((a) => (a.waitingOn === 'you' || a.parts?.some((p) => p.waitingOn === 'you')) && !failed(a)).map((a) => ({ a, t })));
  if (mine.length === 0) return null;
  return (
    <Card padding={14} style={{ gap: 10 }}>
      <View style={[styles.rowHead, { gap: 12 }]}>
        <IconTile icon={FileWarning} size={44} radius={12} iconSize={20} />
        <Text variant="bodyLgStrong" color="primary" style={{ flex: 1 }}>
          Танаас хүлээгдэж байна
        </Text>
      </View>
      {mine.map(({ a, t }) => (
        <ApplicationRow key={a.key} a={a} track={t} title={schoolTitle(a, t)} />
      ))}
    </Card>
  );
}

const styles = StyleSheet.create({
  row: { gap: 6, padding: 12, borderRadius: 12, backgroundColor: palette.ground },
  rowHead: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  dots: { flexDirection: 'row', gap: 4 },
  dot: { flex: 1, height: 4, borderRadius: 2, maxWidth: 28 },
  part: { gap: 4, paddingTop: 10, borderTopWidth: 1, borderTopColor: palette.line },
  docs: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  contractDone: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  check: { width: 28, height: 28, borderRadius: 14, backgroundColor: palette.lime, alignItems: 'center', justifyContent: 'center' },
});
