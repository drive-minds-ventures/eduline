import { Check, ChevronDown, FileUp, FolderOpen, ChevronRight } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { useStep3, type DocState } from '@/state/step3';
import { palette, radius } from '@/theme';
import { Card, Chip, Icon, NumberBadge, ProgressBar, Text, TextField } from '@/ui';

import type { Field, Section, Values } from './definitions';
import { pickAndAttach, useDocState } from './upload';

/* ───────────── Form section card (M25–M27) ───────────── */

export function SectionCard({
  n,
  section,
  state,
  values,
  onOpen,
  onDocuments,
}: {
  n: number;
  section: Section;
  state: 'done' | 'open' | 'idle';
  values: Values;
  onOpen: () => void;
  onDocuments: () => void;
}) {
  if (state === 'open') {
    return (
      <Card variant="highlight" style={{ gap: 14 }}>
        <View style={styles.headRow}>
          <NumberBadge n={n} state="active" />
          <Text variant="h5" style={{ fontFamily: 'Inter_700Bold' }}>
            {section.title}
          </Text>
        </View>
        {section.fields.map((f, i) => (
          <FieldView key={i} field={f} values={values} onDocuments={onDocuments} />
        ))}
      </Card>
    );
  }

  const done = state === 'done';
  return (
    <Card padding={14} onPress={done ? undefined : onOpen} accessibilityLabel={section.title}>
      <View style={styles.headRow}>
        {done ? (
          <View style={styles.doneBadge}>
            <Icon icon={Check} size={16} color="primary" strokeWidth={3} />
          </View>
        ) : (
          <NumberBadge n={n} state="idle" />
        )}
        <View style={{ flex: 1 }}>
          <Text variant="bodyBold" color="primary">
            {section.title}
          </Text>
          <Text variant="caption" color="textMuted" numberOfLines={1}>
            {done ? section.summary(values) || 'Бөглөсөн' : section.subtitle}
          </Text>
        </View>
        {done ? (
          <Pressable accessibilityRole="button" accessibilityLabel={`${section.title} засах`} onPress={onOpen} style={styles.edit}>
            <Text variant="captionStrong" color="primary" style={{ fontFamily: 'Inter_700Bold' }}>
              Засах
            </Text>
          </Pressable>
        ) : (
          <Icon icon={ChevronDown} size={20} color="textMuted" />
        )}
      </View>
    </Card>
  );
}

function FieldView({ field: f, values, onDocuments }: { field: Field; values: Values; onDocuments: () => void }) {
  const setValue = useStep3((s) => s.setValue);
  const pick = useStep3((s) => s.pick);

  switch (f.kind) {
    case 'text':
      return (
        <TextField
          label={f.label}
          optional={f.optional}
          placeholder={f.placeholder}
          keyboardType={f.keyboard ?? 'default'}
          value={(values[f.key] as string) ?? ''}
          onChangeText={(t) => setValue(f.key, t)}
        />
      );
    case 'row':
      return (
        <View style={styles.row}>
          {f.fields.map((sub, i) => (
            <View key={i} style={{ flex: 1 }}>
              <FieldView field={sub} values={values} onDocuments={onDocuments} />
            </View>
          ))}
        </View>
      );
    case 'chips': {
      const v = values[f.key];
      const selected = (o: string) => (Array.isArray(v) ? v.includes(o) : v === o);
      return (
        <View style={{ gap: 8 }}>
          <Text variant="label">{f.label}</Text>
          <View style={styles.chips}>
            {f.options.map((o) => (
              <Chip key={o} label={o} selected={selected(o)} onPress={() => pick(f.key, o, f.multi)} />
            ))}
          </View>
        </View>
      );
    }
    case 'upload':
      return <UploadTile docId={f.docId} title={f.title} />;
    case 'documents':
      return (
        <Pressable accessibilityRole="button" onPress={onDocuments} style={styles.upload}>
          <Icon icon={FolderOpen} size={22} color="primary" />
          <View style={{ flex: 1 }}>
            <Text variant="bodyBold" color="primary">
              {f.title}
            </Text>
            <Text variant="small" color="textMuted">
              {f.subtitle}
            </Text>
          </View>
          <Icon icon={ChevronRight} size={20} color="primary" />
        </Pressable>
      );
  }
}

/* ───────────── Upload tile (dashed) ───────────── */

export const docStatusLabel: Record<Exclude<DocState['status'], 'uploading'>, string> = {
  missing: 'Дутуу',
  reviewing: 'Шалгаж байна',
  verified: 'Шалгагдсан',
};

export function UploadTile({ docId, title }: { docId: string; title: string }) {
  const doc = useDocState(docId);
  const [err, setErr] = useState<string | null>(null);
  const attached = doc && doc.status !== 'missing';
  const subtitle = err
    ? err
    : !attached
      ? 'PDF, JPG · 10MB хүртэл'
      : doc.status === 'uploading'
        ? `${doc.fileName} · илгээж байна${doc.progress != null ? ` ${doc.progress}%` : '…'}`
        : `${doc.fileName}${doc.size ? ` · ${doc.size}` : ''} · ${docStatusLabel[doc.status]}`;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={title}
      disabled={doc?.status === 'uploading'}
      onPress={async () => {
        setErr(null);
        setErr((await pickAndAttach(docId)) ?? null);
      }}
      style={[styles.upload, attached && styles.uploadDone]}>
      <Icon icon={attached ? Check : FileUp} size={22} color={attached ? palette.greenText : palette.navy} />
      <View style={{ flex: 1, gap: 2 }}>
        <Text variant="bodyBold" color="primary">
          {attached ? title.replace(' оруулах', '') : title}
        </Text>
        <Text variant="small" color={err ? palette.redDeep : attached ? 'success' : 'textMuted'}>
          {subtitle}
        </Text>
        {doc?.status === 'uploading' && doc.progress != null && <ProgressBar value={(doc.progress ?? 0) / 100} height={4} color={palette.navy} />}
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  headRow: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  doneBadge: { width: 30, height: 30, borderRadius: 15, backgroundColor: palette.lime, alignItems: 'center', justifyContent: 'center' },
  edit: { height: 36, paddingHorizontal: 12, borderRadius: radius.md, backgroundColor: palette.blueSoft, justifyContent: 'center' },
  row: { flexDirection: 'row', gap: 10 },
  chips: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  upload: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    padding: 12,
    borderRadius: radius.lg,
    borderWidth: 1.5,
    borderStyle: 'dashed',
    borderColor: palette.blueMuted,
  },
  uploadDone: { borderStyle: 'solid', borderColor: palette.forest, backgroundColor: palette.greenWash },
});
