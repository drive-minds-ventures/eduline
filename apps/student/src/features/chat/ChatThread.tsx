import { router, useFocusEffect } from 'expo-router';
import { useSession } from '@/state/session';
import { studentAction } from './studentAction';
import { useGet, useReloadOnFocus } from '@/lib/useGet';
import type { StudentChecklists, StudentChatMessage } from '@eduline/api';
import { getDocumentAsync, type DocumentPickerAsset } from 'expo-document-picker';
import { ArrowLeft, FileText, MessageSquareText, Paperclip, Send, X } from 'lucide-react-native';
import { useCallback, useRef, useState } from 'react';
import { ActivityIndicator, FlatList, Linking, Platform, StyleSheet, View } from 'react-native';

import { colors, palette, radius, size, space } from '@/theme';
import { criticalFailure } from '@/features/diagnostics/criticalFailure';
import { ApiError } from '@/lib/api';
import { Avatar, Button, Card, IconButton, IconTile, Screen, Text, TextField } from '@/ui';

import { goBack } from '@/features/navigation';
import { ProgramSwitcher } from '@/features/ProgramSwitcher';

import { KT_CHAT, getChatAttachmentURL, type ChatProgram } from './api';
import { useChat } from './useChat';

const dateTime = new Intl.DateTimeFormat('mn', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' });
// A full stop, comma or bracket after a link is the sentence's, not the link's.
const urlPattern = /(https?:\/\/[^\s<>]*[^\s<>.,;:!?)\]}'"»”])/gi;
const attachmentTypes = ['application/pdf', 'image/jpeg', 'image/png', 'image/gif', 'image/webp'];
const tooLarge = 'Файл 10 МБ-аас их байна. Жижиг файл сонгоно уу.';
const wrongType = 'Энэ төрлийн файл илгээх боломжгүй. PDF эсвэл зураг (JPG, PNG, GIF, WebP) сонгоно уу.';

/** Who the chat is with, in the screen's words. */
const WORDS = {
  advisor: {
    who: 'Зөвлөх',
    title: 'Зөвлөх',
    sub: 'Эдүлайны зөвлөхтэй чатлах',
    welcome: 'Зөвлөхтэйгөө холбогдоорой',
    ask: 'Сургууль, элсэлт болон бичиг баримтын талаар асуугаарай.',
  },
  kt: {
    who: 'KT-ийн агент',
    title: 'KT-ийн агент',
    sub: 'Дугаар, SIM, төлбөрийн асуулт',
    welcome: 'KT-ийн агентаас асуугаарай',
    ask: 'Дугаар, багц, SIM карт, сарын төлбөрийн талаар бичээрэй. Агент хариулахад танд мэдэгдэл ирнэ.',
  },
};

type Checklist = { list?: StudentChecklists['forms']; error: string | null };

function ActionChecklist({ list, error }: Checklist) {
  const [expanded, setExpanded] = useState(false);
  if (error) return <Text variant="caption" color="danger">{error}</Text>;
  if (!list) return <ActivityIndicator color={colors.primary} />;
  const { rows, done, total } = list;
  if (!rows.length) return <Text variant="caption">Одоогоор шаардлагатай зүйл алга</Text>;
  return <>
    <Text variant="smallStrong" color="primary">{done}/{total}</Text>
    {rows.slice(0, expanded ? rows.length : 3).map(row => (
      <View key={row.id} style={{ flexDirection: 'row', gap: space[2] }}>
        <Text color="primary">{row.done ? '✓' : '○'}</Text>
        <Text variant="small" style={{ flex: 1 }}>{row.title}</Text>
      </View>
    ))}
    {rows.length > 3 && <Button size="sm" variant="ghost" onPress={() => setExpanded(!expanded)}
      label={expanded ? 'Хураах' : `Бүгдийг харах (${rows.length})`} />}
  </>;
}

function ChatBubble({ message, mine, startsGroup, docs, forms, program }: { docs: Checklist; forms: Checklist; message: StudentChatMessage; mine: boolean; startsGroup: boolean; program: ChatProgram }) {
  const group = useSession(s => s.user?.group);
  const action = studentAction(message.body, !mine && !!message.senderId, group);
  const checklist = action?.href === '/documents' ? docs
    : action?.href === '/advisor-forms' || typeof action?.href === 'object' ? forms : undefined;
  const text = action?.text ?? message.body;
  const [linkError, setLinkError] = useState(false);
  const time = dateTime.format(new Date(message.createdAt));
  const name = message.senderName?.trim() || (mine ? 'Та' : WORDS[program === KT_CHAT ? 'kt' : 'advisor'].who);
  const initials = name.split(/\s+/).slice(0, 2).map((part) => Array.from(part)[0]).join('').toLocaleUpperCase();
  return (
    <View style={[styles.message, mine ? styles.messageSent : styles.messageReceived]}>
      {startsGroup && (
        <View style={styles.sender}>
          <Avatar initial={initials} size={26} />
          <Text variant="smallStrong" color="textMuted" numberOfLines={1} style={styles.senderName}>{name}</Text>
        </View>
      )}
      <View style={[styles.bubble, mine ? styles.bubbleSent : styles.bubbleReceived, checklist && styles.actionBubble]}>
        {!!text && <Text color={mine ? 'onPrimary' : 'text'} style={styles.messageText} selectable>
          {text.split(urlPattern).map((part, index) =>
            index % 2 === 0 ? part : (
              <Text
                key={index}
                color={mine ? 'onPrimary' : 'link'}
                style={styles.link}
                accessibilityRole="link"
                onPress={() => { void Linking.openURL(part).catch(() => setLinkError(true)); }}>
                {part}
              </Text>
            ),
          )}
        </Text>}
        {action && <View style={{ gap: space[2], paddingVertical: space[2], borderLeftWidth: 3, borderLeftColor: colors.primary, paddingLeft: space[3] }}>
          <Text variant="kicker" color="primary">Зөвлөхийн хүсэлт</Text>
          {!!action.title && action.title !== action.label && <Text variant="bodyBold">{action.title}</Text>}
          {checklist && <ActionChecklist {...checklist} />}
          <Button size="sm" label={action.label} onPress={() => router.push(action.href)} />
        </View>}
        {message.attachments.filter((file) => !!file?.id).map((file) => (
          <Button
            key={file.id}
            label={file.name}
            iconLeft={FileText}
            size="sm"
            variant="secondary"
            onPress={() => {
              void getChatAttachmentURL(program, file.id).then(({ url }) => Linking.openURL(url)).catch(() => setLinkError(true));
            }}
          />
        ))}
      </View>
      <Text variant="small" color="textMuted">{time}</Text>
      {linkError && <Text variant="small" color="danger">Холбоос эсвэл хавсралтыг нээж чадсангүй.</Text>}
    </View>
  );
}

/**
 * One program's chat. program is set for a student in two programs (each has its own chat and consultant), and to
 * KT_CHAT for the chat with the KT agent, a screen of its own with a back button instead of a tab.
 */
export function ChatThread({ accountId, program }: { accountId: string; program?: ChatProgram }) {
  const kt = program === KT_CHAT;
  const words = WORDS[kt ? 'kt' : 'advisor'];
  const { messages, loading, error, live, hasOlder, loadingOlder, loadOlder, send, retry } = useChat(program);
  const hasRequests = messages.some(m => m.senderId && m.senderId !== accountId && m.body.includes('https://student.eduline.mn/'));
  const { data, error: listError, reload } = useGet<StudentChecklists>(hasRequests ? '/v1/checklists' : null);
  useReloadOnFocus(reload);
  useFocusEffect(useCallback(() => {
    if (!hasRequests) return;
    const timer = setInterval(reload, 15000);
    return () => clearInterval(timer);
  }, [hasRequests, reload]));
  const docs = { error: listError, list: data?.materials };
  const forms = { error: listError, list: data?.forms };

  const [draft, setDraft] = useState('');
  const [file, setFile] = useState<DocumentPickerAsset | File>();
  const [fileError, setFileError] = useState('');
  const [sending, setSending] = useState(false);
  const [sendError, setSendError] = useState(false);
  const pending = useRef(false);
  const attempt = useRef<{ body: string; file: typeof file; id: string }>(undefined);
  const webInput = useRef<HTMLInputElement>(null);

  const selectAttachment = (selected: DocumentPickerAsset | File) => {
    if ((selected.size ?? 0) > 10 * 1024 * 1024) {
      setFileError(tooLarge);
      return;
    }
    setFile(selected);
  };

  const pickAttachment = async () => {
    setFileError('');
    if (Platform.OS === 'web') {
      webInput.current?.click();
      return;
    }
    try {
      const result = await getDocumentAsync({
        type: attachmentTypes,
        copyToCacheDirectory: true,
      });
      if (result.canceled) return;
      selectAttachment(result.assets[0]);
    } catch {
      setFileError('Файл сонгогчийг нээж чадсангүй. Дахин оролдоно уу.');
    }
  };

  const submit = async () => {
    const body = draft.trim();
    if ((!body && !file) || pending.current) return;
    pending.current = true;
    setSending(true);
    setSendError(false);
    setFileError('');
    if (!attempt.current || attempt.current.body !== body || attempt.current.file !== file) {
      attempt.current = { body, file, id: `${Date.now()}-${Math.random().toString(36).slice(2)}-${Math.random().toString(36).slice(2)}` };
    }
    const clientMessageId = attempt.current.id;
    const reportFailure = criticalFailure(file ? 'chat_attachment' : 'chat_send');
    try {
      if (file) {
        const form = new FormData();
        form.append('body', body);
        form.append('clientMessageId', clientMessageId);
        if ('uri' in file) {
          form.append('file', { uri: file.uri, name: file.name, type: file.mimeType ?? 'application/octet-stream' } as unknown as Blob);
        } else {
          form.append('file', file, file.name);
        }
        await send(form);
        setFile(undefined);
      } else {
        await send(body, clientMessageId);
      }
      attempt.current = undefined;
      setDraft((current) => current === draft ? '' : current);
    } catch (error) {
      reportFailure(error);
      if (file && error instanceof ApiError && [413, 415].includes(error.status)) {
        setFileError(error.status === 413 ? tooLarge : wrongType);
      } else if (file && error instanceof ApiError && error.code === 'storage_unavailable') {
        setFileError('Файл хадгалах үйлчилгээ түр ажиллахгүй байна. Дараа дахин оролдоно уу.');
      } else {
        setSendError(true);
      }
    } finally {
      pending.current = false;
      setSending(false);
    }
  };

  return (
    <Screen
      inTabs={!kt}
      keyboard
      scroll={false}
      padding="none"
      contentStyle={styles.content}
      header={
        <View style={styles.headerWrap}>
        <View style={styles.header}>
          {kt ? (
            <IconButton icon={ArrowLeft} accessibilityLabel="Буцах" onPress={() => goBack('/partners/kt')} />
          ) : (
            <IconTile icon={MessageSquareText} bg={palette.blueSoft} fg={palette.navy} />
          )}
          <View style={styles.title}>
            <Text variant="h4">{words.title}</Text>
            <Text variant="caption" color="textMuted">{words.sub}</Text>
          </View>
          <View style={[styles.connection, live && styles.connectionLive]}>
            <Text variant="smallStrong" color={live ? 'success' : 'textMuted'}>
              {live ? 'Холбогдсон' : 'Холбогдож байна'}
            </Text>
          </View>
        </View>
        {/* Each program has its own chat and consultant: the switcher picks which one this is. */}
        {program && !kt && <View style={styles.switcher}><ProgramSwitcher /></View>}
        </View>
      }>
      {error && (
        <View style={styles.errorRow}>
          <Text variant="caption" color="danger">Мессежүүдийг ачаалж чадсангүй.</Text>
          <Button label="Дахин оролдох" size="xs" variant="ghost" onPress={() => { void retry(); }} />
        </View>
      )}
      {loading && messages.length === 0 ? (
        <View style={styles.empty}><ActivityIndicator color={colors.primary} /></View>
      ) : messages.length === 0 ? (
        <View style={styles.empty}>
          {!error && (
            <Card padding={space[5]} style={styles.welcome}>
              <IconTile icon={MessageSquareText} bg={palette.greenSoft} fg={palette.greenText} />
              <Text variant="title" align="center">{words.welcome}</Text>
              <Text color="textMuted" align="center">{words.ask}</Text>
            </Card>
          )}
        </View>
      ) : (
        <FlatList
          inverted
          data={messages}
          keyExtractor={(item) => String(item.id)}
          keyboardShouldPersistTaps="handled"
          contentContainerStyle={styles.list}
          renderItem={({ item, index }) => (
            <ChatBubble docs={docs} forms={forms} message={item} mine={item.senderId === accountId} program={program} startsGroup={
              !messages[index + 1] || item.senderId !== messages[index + 1].senderId
              || Date.parse(item.createdAt) - Date.parse(messages[index + 1].createdAt) >= 5 * 60_000
            } />
          )}
          ListFooterComponent={hasOlder ? (
            <Button label="Өмнөх мессежүүд" variant="ghost" size="sm" loading={loadingOlder} onPress={() => { void loadOlder(); }} />
          ) : undefined}
        />
      )}
      <View style={styles.composer}>
        {sendError && (
          <Text variant="caption" color="danger" accessibilityLiveRegion="polite">
            Мессеж илгээж чадсангүй. Дахин оролдоно уу.
          </Text>
        )}
        {!!fileError && <Text variant="caption" color="danger" accessibilityLiveRegion="polite">{fileError}</Text>}
        {Platform.OS === 'web' && (
          <input
            ref={webInput}
            type="file"
            hidden
            accept={attachmentTypes.join(',')}
            onChange={(event) => {
              const input = event.currentTarget;
              const selected = input.files?.[0];
              if (selected) selectAttachment(selected);
              input.value = '';
            }}
          />
        )}
        {file && (
          <View style={styles.composerRow}>
            <Text variant="caption" style={styles.title} numberOfLines={1}>{file.name}</Text>
            <IconButton icon={X} variant="ghost" accessibilityLabel="Хавсралт хасах" onPress={sending ? undefined : () => { setFile(undefined); setFileError(''); }} />
          </View>
        )}
        <View style={styles.composerRow}>
          <IconButton icon={Paperclip} style={styles.attachButton} accessibilityLabel="Файл хавсаргах" onPress={sending ? undefined : () => { void pickAttachment(); }} />
          <View style={styles.title}>
            <TextField
              accessibilityLabel="Мессеж"
              placeholder="Асуултаа бичнэ үү..."
              value={draft}
              onChangeText={setDraft}
              maxLength={4000}
              multiline
              inputStyle={styles.messageInput}
              returnKeyType="send"
              submitBehavior="submit"
              blurOnSubmit={false}
              onSubmitEditing={Platform.OS === 'web' ? undefined : () => { void submit(); }}
              onKeyPress={Platform.OS !== 'web' ? undefined : (event) => {
                const key = event.nativeEvent as typeof event.nativeEvent & {
                  shiftKey?: boolean; isComposing?: boolean; repeat?: boolean; keyCode?: number;
                };
                if (key.key !== 'Enter' || key.shiftKey || key.isComposing || key.keyCode === 229) return;
                event.preventDefault();
                if (!key.repeat) void submit();
              }}
            />
          </View>
          <Button label="Илгээх" iconLeft={Send} variant="accent" size="md" style={styles.sendButton} loading={sending} disabled={!draft.trim() && !file} onPress={() => { void submit(); }} />
        </View>
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  content: { paddingTop: 0, paddingBottom: 0, gap: 0 },
  headerWrap: { backgroundColor: palette.white, borderBottomWidth: 1, borderColor: colors.border },
  header: { flexDirection: 'row', alignItems: 'center', gap: space[3], padding: space[4] },
  switcher: { paddingHorizontal: space[4], paddingBottom: space[3] },
  title: { flex: 1, minWidth: 0 },
  connection: { backgroundColor: colors.background, borderRadius: radius.pill, paddingHorizontal: space[2], paddingVertical: space[1] },
  connectionLive: { backgroundColor: palette.greenSoft },
  errorRow: { alignItems: 'center', justifyContent: 'center', gap: space[1], paddingHorizontal: space[3], paddingTop: space[2] },
  empty: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: space[5] },
  welcome: { gap: space[3], alignItems: 'center', maxWidth: 360 },
  list: { padding: space[4], gap: space[3] },
  message: { gap: space[1], maxWidth: '84%', minWidth: 0 },
  messageSent: { alignSelf: 'flex-end', alignItems: 'flex-end' },
  messageReceived: { alignSelf: 'flex-start', alignItems: 'flex-start' },
  sender: { flexDirection: 'row', alignItems: 'center', gap: space[2], maxWidth: '100%' },
  senderName: { flexShrink: 1 },
  bubble: { borderRadius: radius.lgCard, paddingVertical: space[2], paddingHorizontal: space[3] },
  actionBubble: { width: 320, maxWidth: '100%' },
  bubbleSent: { backgroundColor: colors.primary, borderBottomRightRadius: radius.xs },
  bubbleReceived: { backgroundColor: palette.white, borderColor: colors.border, borderWidth: 1, borderBottomLeftRadius: radius.xs },
  messageText: { textAlign: 'left', flexShrink: 1 },
  link: { textDecorationLine: 'underline' },
  composer: { padding: space[3], paddingBottom: space[7], gap: space[2], backgroundColor: palette.white, borderTopWidth: 1, borderColor: colors.border },
  composerRow: { flexDirection: 'row', alignItems: 'center', gap: space[2] },
  attachButton: { width: size.input, height: size.input },
  sendButton: { height: size.input },
  messageInput: {
    textAlignVertical: 'center',
    lineHeight: 20,
    paddingVertical: Platform.OS === 'web' ? (size.input - 22) / 2 : 0,
  },
});
