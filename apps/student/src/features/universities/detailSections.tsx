import { MapPin } from 'lucide-react-native';
import { useState } from 'react';
import { Linking, Pressable, StyleSheet, View } from 'react-native';

import type { Scholarship, University, UniversityDetail } from '@/data/types';
import { palette, radius } from '@/theme';
import { Card, Chip, Collapsible, Icon, Tag, Text } from '@/ui';

import { daysLeftLabel, krw, overviewGroups, roundState, scholarshipSections, type RoundState } from './logic';

/* ───────────── Language routes ("аль нэгийг хангахад хангалттай") ───────────── */

export function LanguageGlance({ university: u }: { university: University }) {
  const L = u.lang;
  const boxes: { k: string; v: string; s?: string; na?: boolean; hi?: boolean }[] = [
    {
      k: 'TOPIK',
      v: L.topik == null ? 'Заагаагүй' : L.topik === 0 ? (L.grad ? 'Өргөдөлд шаардлагагүй' : 'Дурын түвшин') : `TOPIK ${L.topik}+`,
      s: [L.topik === 0 && L.grad ? `TOPIK ${L.grad} ${L.atStart ? 'хичээл эхлэхэд' : 'төгсөхөд'}` : '', L.topikNote].filter(Boolean).join(' · '),
      na: L.topik == null,
    },
    {
      k: 'Хэлний сургуулийн түвшин',
      v: L.level == null ? 'Заагаагүй' : L.level === 0 ? 'Сургалт төгссөн байх' : `${L.level}+ түвшин`,
      s: L.levelNote,
      na: L.level == null,
    },
    {
      k: 'IELTS',
      v: L.ielts == null ? 'Хүлээн авахгүй' : L.ielts === 0 ? 'Дурын оноо' : `IELTS ${L.ielts.toFixed(1)}+`,
      s: [L.ielts != null ? (L.ieltsSomePrograms ? 'Зарим хөтөлбөр' : 'Бүх мэргэжил') : '', L.ieltsNote].filter(Boolean).join(' · '),
      na: L.ielts == null,
    },
    { k: 'Төгсөхөөс өмнө', v: L.grad ? `TOPIK ${L.grad}` : 'Заагаагүй', s: L.gradNote, na: !L.grad },
    L.route || L.noScore
      ? { k: 'Шалгалт / оноогүй зам', v: L.route ? 'Боломжтой' : 'Зарим хөтөлбөрт оноогүй', s: L.route ?? undefined, hi: true }
      : { k: 'Шалгалт / ярилцлагын зам', v: 'Заагаагүй', s: 'Хэлний оноо шаардлагатай', na: true },
  ];
  return (
    <Card style={{ gap: 10 }}>
      <View style={{ gap: 2 }}>
        <Text variant="bodyBold" color="primary">
          Хэлний шаардлага
        </Text>
        <Text variant="small" color="textMuted">
          Аль нэгийг нь хангахад хангалттай
        </Text>
      </View>
      {boxes.map((b) => (
        <View key={b.k} style={[styles.glance, b.hi && { backgroundColor: palette.greenSoft }, b.na && { opacity: 0.6 }]}>
          <Text variant="small" color="textMuted">
            {b.k}
          </Text>
          <Text variant="bodyBold" color="primary">
            {b.v}
          </Text>
          {!!b.s && (
            <Text variant="small" color="textMuted">
              {b.s}
            </Text>
          )}
        </View>
      ))}
    </Card>
  );
}

/* ───────────── Application rounds ───────────── */

const roundTag: Record<RoundState, { label: string; tone: 'success' | 'warning' | 'neutral' }> = {
  open: { label: 'Нээлттэй', tone: 'success' },
  upcoming: { label: 'Удахгүй', tone: 'warning' },
  closed: { label: 'Хаагдсан', tone: 'neutral' },
  other: { label: 'Өөр элсэлт', tone: 'neutral' },
};

export function Rounds({ university: u }: { university: University }) {
  return (
    <Card style={{ gap: 12 }}>
      <Text variant="bodyBold" color="primary">
        Өргөдлийн шатууд{u.intake ? ` · ${u.intake}` : ''}
      </Text>
      {u.rounds.length === 0 && (
        <Text variant="body" color="textMuted">
          Шат заагаагүй.
        </Text>
      )}
      {u.rounds.map((r, i) => {
        const st = roundState(r);
        const left = st === 'open' ? daysLeftLabel(r.end) : '';
        return (
          <View key={r.n} style={[{ gap: 6 }, i > 0 && styles.topDivider]}>
            <View style={styles.rowBetween}>
              <Text variant="bodyBold">{r.n}-р шат</Text>
              <View style={{ flexDirection: 'row', gap: 6, alignItems: 'center' }}>
                {!!left && (
                  <Text variant="small" color="danger">
                    {left}
                  </Text>
                )}
                <Tag label={roundTag[st].label} tone={roundTag[st].tone} size="sm" />
              </View>
            </View>
            <Line label="Онлайн өргөдөл" value={r.app} />
            <Line label="Бичиг баримт" value={r.doc} />
            <Line label="Дүн гарах" value={r.res} />
          </View>
        );
      })}
    </Card>
  );
}

function Line({ label, value }: { label: string; value?: string }) {
  return (
    <View style={{ gap: 1 }}>
      <Text variant="small" color="textMuted">
        {label}
      </Text>
      <Text variant="body">{value ?? '-'}</Text>
    </View>
  );
}

/* ───────────── Guide text, grouped ───────────── */

export function OverviewGroups({ detail, skip = [] }: { detail: UniversityDetail; skip?: string[] }) {
  return (
    <Card padding={0} style={{ paddingHorizontal: 16 }}>
      {overviewGroups
        .filter((g) => !skip.includes(g.title))
        .map((g, gi, arr) => {
          const rows = g.keys.filter(([k]) => detail.overview[k]);
          if (!rows.length) return null;
          return (
            <Collapsible key={g.title} title={g.title} divider={gi < arr.length - 1}>
              <View style={{ gap: 10 }}>
                {rows.map(([k, label]) => (
                  <Line key={k} label={label} value={detail.overview[k]} />
                ))}
              </View>
            </Collapsible>
          );
        })}
    </Card>
  );
}

export function MapLinks({ university: u }: { university: University }) {
  if (!u.maps.length) return null;
  return (
    <View style={{ flexDirection: 'row', flexWrap: 'wrap', gap: 8 }}>
      {u.maps.map((m) => (
        <Pressable key={m.url} accessibilityRole="link" onPress={() => Linking.openURL(m.url)} style={styles.map}>
          <Icon icon={MapPin} size={16} color="primary" />
          <Text variant="captionStrong" color="primary">
            {m.label || 'Газрын зураг'}
          </Text>
        </Pressable>
      ))}
    </View>
  );
}

/* ───────────── Scholarships ───────────── */

export function ScholarshipList({ scholarships }: { scholarships: Scholarship[] }) {
  const tracks = [...new Set(scholarships.map((s) => s.track).filter((t): t is string => !!t && !/^(all|бүгд|бүх)/i.test(t)))];
  const [track, setTrack] = useState<string | null>(null);
  if (!scholarships.length)
    return (
      <Text variant="body" color="textMuted">
        Гарын авлагад тэтгэлэг заагаагүй.
      </Text>
    );
  const visible = scholarships.filter((s) => !track || !s.track || s.track === track);
  return (
    <View style={{ gap: 14 }}>
      {tracks.length > 1 && (
        <View style={{ flexDirection: 'row', flexWrap: 'wrap', gap: 8 }}>
          <Chip label="Бүгд" size="md" selected={!track} onPress={() => setTrack(null)} />
          {tracks.map((t) => (
            <Chip key={t} label={t} size="md" selected={track === t} onPress={() => setTrack(t)} />
          ))}
        </View>
      )}
      {scholarshipSections.map((sec) => {
        const list = visible.filter((s) => s.section === sec.value);
        if (!list.length) return null;
        return (
          <View key={sec.value} style={{ gap: 8 }}>
            <View style={{ gap: 2 }}>
              <Text variant="bodyBold" color="primary">
                {sec.title}
              </Text>
              <Text variant="small" color="textMuted">
                {sec.description}
              </Text>
            </View>
            {list.map((s, i) => (
              <Card key={i} padding={14} style={{ gap: 6 }}>
                <View style={styles.rowBetween}>
                  <Text variant="bodyBold" style={{ flex: 1 }}>
                    {s.type}
                  </Text>
                  {s.period && <Tag label={s.period} tone="neutral" size="sm" />}
                </View>
                <Text variant="bodyBold" color="success">
                  {s.benefit}
                </Text>
                {s.criterion && <Line label="Шалгуур" value={s.criterion} />}
                {s.appliesTo && <Line label="Хэнд" value={s.appliesTo} />}
                {s.when && <Line label="Хэзээ / хэрхэн" value={s.when} />}
                {s.track && (
                  <Text variant="small" color="textMuted">
                    Хөтөлбөр: {s.track}
                  </Text>
                )}
              </Card>
            ))}
          </View>
        );
      })}
    </View>
  );
}

/* ───────────── Tuition & dorms ───────────── */

export function TuitionList({ detail }: { detail: UniversityDetail }) {
  return (
    <View style={{ gap: 10 }}>
      {detail.tuition.length === 0 && (
        <Text variant="body" color="textMuted">
          Гарын авлагад заагаагүй.
        </Text>
      )}
      {detail.tuition.map((t, i) => (
        <Card key={i} padding={14} style={{ gap: 6 }}>
          <View style={styles.rowBetween}>
            <Text variant="bodyBold" style={{ flex: 1 }}>
              {t.group}
            </Text>
            <Text variant="bodyBold" color="primary">
              {krw(t.perSemester)}
            </Text>
          </View>
          {t.appliesTo && (
            <Text variant="caption" color="textMuted">
              {t.appliesTo}
            </Text>
          )}
          {t.oneTime != null && (
            <Text variant="small" color="textMuted">
              Нэг удаагийн төлбөр (1-р улирал): {krw(t.oneTime)}
            </Text>
          )}
          {(t.basis || t.notes) && (
            <Text variant="small" color="textMuted">
              {[t.basis, t.notes].filter(Boolean).join(' · ')}
            </Text>
          )}
        </Card>
      ))}
      {(detail.overview['Tuition payment / registration'] || detail.overview['Financial requirement']) && (
        <Card padding={14} style={{ gap: 10 }}>
          <Text variant="bodyBold" color="primary">
            Төлбөр төлөлт
          </Text>
          {detail.overview['Tuition payment / registration'] && <Line label="Төлөх хугацаа / бүртгэл" value={detail.overview['Tuition payment / registration']} />}
          {detail.overview['Financial requirement'] && <Line label="Санхүүгийн шаардлага" value={detail.overview['Financial requirement']} />}
        </Card>
      )}
    </View>
  );
}

export function DormList({ detail }: { detail: UniversityDetail }) {
  if (!detail.dorms.length)
    return (
      <Text variant="body" color="textMuted">
        Гарын авлагад дотуур байрны мэдээлэл алга. Зөвлөх тань ойролцоох байр хайхад тусална.
      </Text>
    );
  return (
    <View style={{ gap: 10 }}>
      {detail.dorms.map((d, i) => (
        <Card key={i} padding={14} style={{ gap: 4 }}>
          <View style={styles.rowBetween}>
            <Text variant="bodyBold" style={{ flex: 1 }}>
              {d.room ?? d.name}
            </Text>
            <Text variant="bodyBold" color="primary">
              {krw(d.fee)}
            </Text>
          </View>
          {d.room && (
            <Text variant="caption" color="textMuted">
              {d.name}
            </Text>
          )}
          {(d.period || d.notes) && (
            <Text variant="small" color="textMuted">
              {[d.period, d.notes].filter(Boolean).join(' · ')}
            </Text>
          )}
        </Card>
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  glance: { backgroundColor: palette.ground, borderRadius: radius.lg, padding: 12, gap: 2 },
  rowBetween: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', gap: 10 },
  topDivider: { borderTopWidth: 1, borderTopColor: palette.divider, paddingTop: 12 },
  map: { flexDirection: 'row', gap: 6, alignItems: 'center', borderWidth: 1, borderColor: palette.lineStrong, borderRadius: radius.pill, paddingHorizontal: 12, height: 36 },
});
