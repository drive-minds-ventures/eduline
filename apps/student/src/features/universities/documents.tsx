import type { SchoolDocuments } from '@eduline/api';
import { useEffect, useState } from 'react';
import { StyleSheet, View } from 'react-native';

import { findUniversity, useUniversityDataVersion } from '@/data/universityData';
import { api, ApiError } from '@/lib/api';
import { palette } from '@/theme';
import { Card, Collapsible, Tag, Text } from '@/ui';

/**
 * The documents a university asks for (Бичиг баримт tab), from the backend's requirement lists, which staff keep:
 * GET /v1/school-documents by the page's id. Graduate pages read the master's list; bachelor's and college pages
 * the bachelor's list, where the colleges are.
 */
export type SchoolDocumentsState =
  | { status: 'loading' }
  | { status: 'none' } // no list for this university and level yet
  | { status: 'error' }
  | { status: 'ready'; data: SchoolDocuments };

/** pageId: a university page's id (University.id, or a program choice's universityId). */
export function useSchoolDocuments(pageId: string | null | undefined): SchoolDocumentsState {
  const path = pageId ? `/v1/school-documents?${new URLSearchParams({ page: pageId }).toString()}` : null;
  const [entry, setEntry] = useState<{ path: string; state: SchoolDocumentsState } | null>(null);

  useEffect(() => {
    if (!path) return;
    let active = true;
    api<SchoolDocuments>(path)
      .then((data) => {
        if (active) setEntry({ path, state: { status: 'ready', data } });
      })
      .catch((e: unknown) => {
        if (!active) return;
        const none = e instanceof ApiError && e.status === 404;
        setEntry({ path, state: { status: none ? 'none' : 'error' } });
      });
    return () => {
      active = false;
    };
  }, [path]);

  if (!path) return { status: 'none' };
  return entry?.path === path ? entry.state : { status: 'loading' };
}

export function documentCount(data: SchoolDocuments): number {
  return data.sections.reduce((n, s) => n + s.documents.length, 0);
}

export function SchoolDocumentList({ state }: { state: SchoolDocumentsState }) {
  if (state.status !== 'ready') {
    const text =
      state.status === 'loading'
        ? 'Ачаалж байна…'
        : state.status === 'none'
          ? 'Энэ хөтөлбөрийн жагсаалт одоогоор алга. Зөвлөхөөсөө тодруулаарай.'
          : 'Жагсаалтыг ачаалж чадсангүй. Дараа дахин оролдоно уу.';
    return (
      <Text variant="body" color="textMuted">
        {text}
      </Text>
    );
  }
  return (
    <>
      <Text variant="caption" color="textMuted">
        Энэ сургуульд өгөх бичиг баримт. Аль нь танд хамаатайг зөвлөх тань тодруулж өгнө.
      </Text>
      <Card padding={0} style={{ paddingHorizontal: 16 }}>
        <Sections data={state.data} firstOpen />
      </Card>
    </>
  );
}

function Sections({ data, firstOpen }: { data: SchoolDocuments; firstOpen: boolean }) {
  const { sections } = data;
  return sections.map((s, si) => (
    <Collapsible key={s.key} title={`${s.label} · ${s.documents.length}`} initiallyOpen={firstOpen && si === 0} divider={si < sections.length - 1}>
      <View style={{ gap: 12 }}>
        {s.documents.map((d, di) => (
          <DocumentRow key={`${s.key}-${di}`} index={di + 1} title={d.title} conditional={d.conditional} parts={d.parts} />
        ))}
      </View>
    </Collapsible>
  ));
}

/**
 * On the Documents step (M28): what the university the student chose in step 2 asks for, from the same list as its
 * page's Бичиг баримт tab. A reference only: files go to the advisor through the checklist above it. Missing lists stay visible so students can ask their advisor.
 */
export function ChosenSchoolDocuments({ pageId }: { pageId: string }) {
  useUniversityDataVersion(); // the heading names the university once the list is read
  const state = useSchoolDocuments(pageId);
  const university = findUniversity(pageId);
  if (state.status !== 'ready') {
    return (
      <Card style={{ gap: 8 }}>
        <Text variant="bodyBold">{university?.name ?? 'Сонгосон сургууль'}</Text>
        <SchoolDocumentList state={state} />
      </Card>
    );
  }
  const name = university?.name ?? state.data.school.name;
  return (
    <Card padding={0} style={{ paddingHorizontal: 16 }}>
      <View style={styles.head}>
        <Text variant="caption" color="textMuted">
          {state.data.degree === 'ma' ? 'Магистр' : university?.level === 'college' ? 'Коллеж' : 'Бакалавр'}
        </Text>
        <Text variant="bodyBold">
          {name}: {documentCount(state.data)} бичиг баримт
        </Text>
        <Text variant="caption" color="textMuted">
          Аль нь танд хамаатайг зөвлөх тань тодруулж өгнө.
        </Text>
      </View>
      <Sections data={state.data} firstOpen={false} />
    </Card>
  );
}

function DocumentRow({ index, title, conditional, parts }: { index: number; title: string; conditional: boolean; parts: string[] }) {
  // A title can carry its explanation on the lines after the first ("АПОСТИЛЬ\nДараах 4н бичиг баримтыг …").
  const [head, ...rest] = title.split('\n');
  return (
    <View style={styles.row}>
      <Text variant="captionStrong" color="textMuted" style={styles.num}>
        {index}.
      </Text>
      <View style={{ flex: 1, gap: 4 }}>
        <Text variant="bodyStrong">{head}</Text>
        {rest.length > 0 && (
          <Text variant="caption" color="textMuted">
            {rest.join('\n')}
          </Text>
        )}
        {parts.map((p, i) => (
          <Text key={i} variant="caption">
            • {p}
          </Text>
        ))}
        {conditional && (
          <View style={{ flexDirection: 'row' }}>
            <Tag label="Зарим тохиолдолд" tone="warning" size="sm" />
          </View>
        )}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', gap: 8, paddingBottom: 12, borderBottomWidth: 1, borderBottomColor: palette.divider },
  num: { width: 22, paddingTop: 1 },
  head: { gap: 2, paddingTop: 14, paddingBottom: 4, borderBottomWidth: 1, borderBottomColor: palette.divider },
});
