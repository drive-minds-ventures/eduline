import type { StudentChatMessage } from '@eduline/api';
import { router } from 'expo-router';
import { getDocumentAsync, type DocumentPickerAsset } from 'expo-document-picker';
import { ArrowRight, FileText, MessageSquareText, Paperclip, Send, X } from 'lucide-react-native';
import { useRef, useState } from 'react';
import { ActivityIndicator, FlatList, Linking, Platform, StyleSheet, View } from 'react-native';
import Svg, { Defs, LinearGradient, Rect, Stop } from 'react-native-svg';

import { useSession } from '@/state/session';
import { useUniversityUi } from '@/state/universities';
import { colors, palette, radius, size, space } from '@/theme';
import { criticalFailure } from '@/features/diagnostics/criticalFailure';
import { ApiError } from '@/lib/api';
import { Avatar, Button, Card, Icon, IconButton, IconTile, Screen, Text, TextField } from '@/ui';

import { getChatAttachmentURL } from './api';
import { parseChatAction } from './chatAction';
import { useChat } from './useChat';

const dateTime = new Intl.DateTimeFormat('mn', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' });
const urlPattern = /(https?:\/\/[^\s<>]+)/gi;
const attachmentTypes = ['application/pdf', 'image/jpeg', 'image/png', 'image/gif', 'image/webp'];
const attachmentHint = '10 МБ хүртэлх PDF, JPG, PNG, GIF эсвэл WebP файл сонгоно уу.';

function ChatBubble({ message, mine, startsGroup }: { message: StudentChatMessage; mine: boolean; startsGroup: boolean }) {
  const [linkError, setLinkError] = useState(false);
  const user = useSession((s) => s.user);
  const { action, text } = parseChatAction(message.body, message.senderId, mine, user);
  const time = dateTime.format(new Date(message.createdAt));
  const name = message.senderName?.trim() || (mine ? 'Та' : 'Зөвлөх');
  const initials = name.split(/\s+/).slice(0, 2).map((part) => Array.from(part)[0]).join('').toLocaleUpperCase();
  return (
    <View style={[styles.message, mine ? styles.messageSent : styles.messageReceived, action && styles.actionMessage]}>
      {startsGroup && (
        <View style={styles.sender}>
          <Avatar initial={initials} size={26} />
          <Text variant="smallStrong" color="textMuted" numberOfLines={1} style={styles.senderName}>{name}</Text>
        </View>
      )}
      <View style={action ? styles.action : [styles.bubble, mine ? styles.bubbleSent : styles.bubbleReceived]}>
        {action && (
          <>
            <View pointerEvents="none" style={StyleSheet.absoluteFill}>
              <Svg width="100%" height="100%">
                <Defs>
                  <LinearGradient id={`card-${message.id}`} x1="0%" y1="0%" x2="0%" y2="75%">
                    <Stop offset="0%" stopColor={palette.blueSoft} />
                    <Stop offset="100%" stopColor={palette.white} />
                  </LinearGradient>
                </Defs>
                <Rect width="100%" height="100%" fill={`url(#card-${message.id})`} />
              </Svg>
            </View>
            <View style={styles.actionHeader}>
              <Text variant="kicker" color="primary">ДАРААГИЙН АЛХАМ</Text>
              <View style={styles.actionHeading}>
                <Icon icon={ArrowRight} size={18} color="primary" />
                <Text variant="title" style={{ flex: 1 }}>{action.title}</Text>
              </View>
            </View>
          </>
        )}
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
        {action && (
          <>
            {!text && <Text variant="small" color="textMuted">{action.hint}</Text>}
            <Button label={action.label} size="md" iconRight={ArrowRight} onPress={() => {
              // Return to the student's degree even if they browsed another level earlier.
              if (action.route === '/choose' && user?.group === 'higher') useUniversityUi.getState().reset();
              if (action.route === '/advisor-form') router.push({ pathname: action.route, params: { key: action.key } });
              else router.push(action.route);
            }} />
          </>
        )}
        {message.attachments.filter((file) => !!file?.id).map((file) => (
          <Button
            key={file.id}
            label={file.name}
            iconLeft={FileText}
            size="sm"
            variant="secondary"
            onPress={() => {
              void getChatAttachmentURL(file.id).then(({ url }) => Linking.openURL(url)).catch(() => setLinkError(true));
            }}
          />
        ))}
      </View>
      <Text variant="small" color="textMuted">{time}</Text>
      {linkError && <Text variant="small" color="danger">Холбоос эсвэл хавсралтыг нээж чадсангүй.</Text>}
    </View>
  );
}

export function ChatThread({ accountId }: { accountId: string }) {
  const { messages, loading, error, live, hasOlder, loadingOlder, loadOlder, send, retry } = useChat();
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
      setFileError(attachmentHint);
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
        setFileError(attachmentHint);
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
      inTabs
      keyboard
      scroll={false}
      padding="none"
      contentStyle={styles.content}
      header={
        <View style={styles.header}>
          <IconTile icon={MessageSquareText} bg={palette.blueSoft} fg={palette.navy} />
          <View style={styles.title}>
            <Text variant="h4">Зөвлөх</Text>
            <Text variant="caption" color="textMuted">Эдүлайны зөвлөхтэй чатлах</Text>
          </View>
          <View style={[styles.connection, live && styles.connectionLive]}>
            <Text variant="smallStrong" color={live ? 'success' : 'textMuted'}>
              {live ? 'Холбогдсон' : 'Холбогдож байна'}
            </Text>
          </View>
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
              <Text variant="title" align="center">Зөвлөхтэйгөө холбогдоорой</Text>
              <Text color="textMuted" align="center">Сургууль, элсэлт болон бичиг баримтын талаар асуугаарай.</Text>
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
            <ChatBubble message={item} mine={item.senderId === accountId} startsGroup={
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
            <IconButton icon={X} variant="ghost" accessibilityLabel="Хавсралт хасах" onPress={sending ? undefined : () => setFile(undefined)} />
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
  header: { flexDirection: 'row', alignItems: 'center', gap: space[3], padding: space[4], backgroundColor: palette.white, borderBottomWidth: 1, borderColor: colors.border },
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
  actionMessage: { width: '100%', maxWidth: 360 },
  action: {
    alignSelf: 'stretch', gap: space[3], padding: space[4], overflow: 'hidden',
    borderRadius: radius.xl, borderWidth: 1, borderColor: palette.blueRing,
    borderLeftWidth: space[1], borderLeftColor: colors.primary, backgroundColor: palette.white,
  },
  actionHeader: { gap: space[1] },
  actionHeading: { flexDirection: 'row', alignItems: 'center', gap: space[2] },
  bubble: { borderRadius: radius.lgCard, paddingVertical: space[2], paddingHorizontal: space[3] },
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
