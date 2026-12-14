import type { SchoolDocuments } from '@eduline/api';
import { useEffect, useState } from 'react';
import { StyleSheet, View } from 'react-native';

import type { University } from '@/data/types';
import { api, ApiError } from '@/lib/api';
import { palette } from '@/theme';
import { Card, Collapsible, Tag, Text } from '@/ui';

/**
 * The documents a university asks for (Бичиг баримт tab). The list comes from the backend, which staff keep, not
 * from the bundled University Finder data: GET /v1/school-documents by the page's name and level. Graduate pages
 * read the master's list; bachelor's and college pages the bachelor's list, where the colleges are.
 */
export type SchoolDocumentsState =
  | { status: 'loading' }
  | { status: 'none' } // no list for this university and level yet
  | { status: 'error' }
  | { status: 'ready'; data: SchoolDocuments };

export function useSchoolDocuments(u: University | null | undefined): SchoolDocumentsState {
  const path = u
    ? `/v1/school-documents?${new URLSearchParams({ name: u.name, degree: u.level === 'grad' ? 'ma' : 'ba' }).toString()}`
    : null;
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
          ? 'Энэ сургуулийн бичиг баримтын жагсаалт удахгүй нэмэгдэнэ.'
          : 'Жагсаалтыг ачаалж чадсангүй. Дараа дахин оролдоно уу.';
    return (
      <Text variant="body" color="textMuted">
        {text}
      </Text>
    );
  }
  const { sections } = state.data;
  return (
    <>
      <Text variant="caption" color="textMuted">
        Энэ сургуульд өгөх бичиг баримт. Аль нь танд хамаатайг зөвлөх тань тодруулж өгнө.
      </Text>
      <Card padding={0} style={{ paddingHorizontal: 16 }}>
        {sections.map((s, si) => (
          <Collapsible key={s.key} title={`${s.label} · ${s.documents.length}`} initiallyOpen={si === 0} divider={si < sections.length - 1}>
            <View style={{ gap: 12 }}>
              {s.documents.map((d, di) => (
                <DocumentRow key={`${s.key}-${di}`} index={di + 1} title={d.title} conditional={d.conditional} parts={d.parts} />
              ))}
            </View>
          </Collapsible>
        ))}
      </Card>
    </>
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
});
