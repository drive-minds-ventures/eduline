import { Image } from 'expo-image';
import { router, type Href } from 'expo-router';
import * as WebBrowser from 'expo-web-browser';
import markdownit, { type Token } from 'markdown-it';
import { ChevronRight, FileText } from 'lucide-react-native';
import { createContext, Fragment, useContext, useMemo, useState, type ReactNode } from 'react';
import { Linking, Platform, Pressable, ScrollView, StyleSheet, Text as RNText, View } from 'react-native';

import { fontFamily, palette } from '@/theme';
import { Icon, IconTile, Text } from '@/ui';

/**
 * Post bodies (M41): markdown parsed with markdown-it, drawn with the app's own type and colours (no WebView).
 * Supports headings, **bold**, _italic_, ~~strike~~, `code`, links, images, quotes, lists (nested), tables,
 * code blocks and rules. Raw HTML is off. Uploaded files are storage keys in the text: images
 * ![alt](posts/<uuid>/<uuid>.png) and PDFs [name](posts/<uuid>/<uuid>.pdf); `files` (from the API) turns them
 * into short-lived links. A PDF on its own line is drawn as a file card.
 */

const md = markdownit({ html: false, linkify: true, breaks: true, typographer: false });

type Node = {
  type: string;
  tag: string;
  attrs: Record<string, string>;
  content: string;
  info: string;
  hidden: boolean;
  children: Node[];
};

/** markdown-it's flat token list → a tree (x_open … x_close become one node `x`). */
function toTree(tokens: Token[]): Node[] {
  const root: Node[] = [];
  const stack: Node[][] = [root];
  for (const t of tokens) {
    const top = stack[stack.length - 1];
    if (t.nesting === -1) {
      if (stack.length > 1) stack.pop();
      continue;
    }
    const node: Node = {
      type: t.nesting === 1 ? t.type.replace(/_open$/, '') : t.type,
      tag: t.tag,
      attrs: Object.fromEntries((t.attrs ?? []).map(([k, v]) => [k, String(v)])),
      content: t.content,
      info: t.info,
      hidden: t.hidden,
      children: t.children ? toTree(t.children) : [],
    };
    top.push(node);
    if (t.nesting === 1) stack.push(node.children);
  }
  return root;
}

export function parseMarkdown(source: string): Node[] {
  return toTree(md.parse(source ?? '', {}));
}

/** Plain text of a node, for image alts and accessibility labels. */
function plain(nodes: Node[]): string {
  return nodes.map((n) => (n.type === 'text' || n.type === 'code_inline' ? n.content : plain(n.children))).join('');
}

/** key → link for the post's uploaded files (Post.files). */
const FilesCtx = createContext<Record<string, string>>({});

const isFileKey = (href: string) => /^posts\/[0-9a-f-]{36}\/[0-9a-f-]{36}\.\w+$/.test(href);

/**
 * Opens a link: an uploaded file (PDF) by its signed link, app routes ("/news/…") in the app, web pages and
 * files in the in-app browser, mail/phone in their apps.
 */
function openLink(href: string, files: Record<string, string>) {
  if (isFileKey(href)) {
    if (files[href]) void WebBrowser.openBrowserAsync(files[href]);
    return;
  }
  if (href.startsWith('/')) return router.push(href as Href);
  if (/^https?:\/\//i.test(href)) return void WebBrowser.openBrowserAsync(href);
  void Linking.openURL(href).catch(() => {});
}

const mono = Platform.select({ ios: 'Menlo', default: 'monospace' });

/* ───────────── inline ───────────── */

function inline(nodes: Node[], key = ''): ReactNode[] {
  return nodes.map((n, i) => {
    const k = `${key}.${i}`;
    switch (n.type) {
      case 'text':
        return n.content;
      case 'softbreak':
        return ' ';
      case 'hardbreak':
        return '\n';
      case 'strong':
        return (
          <RNText key={k} style={{ fontFamily: fontFamily.bold }}>
            {inline(n.children, k)}
          </RNText>
        );
      case 'em':
        return (
          <RNText key={k} style={{ fontStyle: 'italic' }}>
            {inline(n.children, k)}
          </RNText>
        );
      case 's':
        return (
          <RNText key={k} style={{ textDecorationLine: 'line-through' }}>
            {inline(n.children, k)}
          </RNText>
        );
      case 'code_inline':
        return (
          <RNText key={k} style={styles.codeInline}>
            {n.content}
          </RNText>
        );
      case 'link':
        return (
          <LinkText key={k} href={n.attrs.href ?? ''}>
            {inline(n.children, k)}
          </LinkText>
        );
      case 'image':
        return null; // drawn as a block by Paragraph
      default:
        return n.children.length ? <Fragment key={k}>{inline(n.children, k)}</Fragment> : n.content;
    }
  });
}

function LinkText({ href, children }: { href: string; children: ReactNode }) {
  const files = useContext(FilesCtx);
  return (
    <RNText style={styles.link} onPress={() => openLink(href, files)} accessibilityRole="link">
      {children}
    </RNText>
  );
}

/** A PDF on its own line: a card with the file's name that opens it. */
function FileCard({ href, name }: { href: string; name: string }) {
  const files = useContext(FilesCtx);
  if (!files[href]) return null;
  const label = name.trim() || 'Файл';
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`${label}, PDF нээх`}
      onPress={() => openLink(href, files)}
      style={({ pressed }) => [styles.file, pressed && { opacity: 0.7 }]}>
      <IconTile icon={FileText} size={44} radius={12} bg={palette.redSoft} fg={palette.redDeep} iconSize={22} />
      <View style={{ flex: 1, gap: 2 }}>
        <Text variant="bodyStrong" color="primary" numberOfLines={2}>
          {label}
        </Text>
        <Text variant="small" color="textMuted">
          PDF · Нээх
        </Text>
      </View>
      <Icon icon={ChevronRight} size={20} color="textMuted" />
    </Pressable>
  );
}

/* ───────────── blocks ───────────── */

type Ctx = { files: Record<string, string>; size: 'lg' | 'md' };

function Paragraph({ node, ctx, color }: { node: Node; ctx: Ctx; color?: string }) {
  const children = node.children[0]?.children ?? [];
  // A paragraph that is only a link to an uploaded file: the file card.
  const solid = children.filter((c) => !(c.type === 'text' && !c.content.trim()));
  if (solid.length === 1 && solid[0].type === 'link' && isFileKey(solid[0].attrs.href ?? '')) {
    return <FileCard href={solid[0].attrs.href} name={plain(solid[0].children)} />;
  }
  // Images break the paragraph: text before, the image, text after.
  const parts: ({ text: Node[] } | { image: Node })[] = [];
  for (const c of children) {
    if (c.type === 'image') parts.push({ image: c });
    else {
      const last = parts[parts.length - 1];
      if (last && 'text' in last) last.text.push(c);
      else parts.push({ text: [c] });
    }
  }
  return (
    <>
      {parts.map((p, i) => {
        if ('image' in p) return <BodyImage key={i} src={p.image.attrs.src ?? ''} alt={plain(p.image.children)} files={ctx.files} />;
        const text = p.text.filter((n) => !(n.type === 'softbreak' || n.type === 'hardbreak' || (n.type === 'text' && !n.content.trim())));
        if (!text.length) return null;
        return (
          <Text key={i} variant={ctx.size === 'lg' ? 'bodyLg' : 'body'} color={color ?? palette.inkSoft}>
            {inline(p.text)}
          </Text>
        );
      })}
    </>
  );
}

/** An image from the post: full width, its own aspect ratio, the alt text as a caption. */
function BodyImage({ src, alt, files }: { src: string; alt: string; files: Record<string, string> }) {
  const [ratio, setRatio] = useState(16 / 9);
  const uri = files[src] ?? (/^https:\/\//i.test(src) ? src : null);
  if (!uri) return null;
  return (
    <View style={{ gap: 6 }}>
      <Image
        source={{ uri }}
        style={[styles.image, { aspectRatio: ratio }]}
        contentFit="cover"
        transition={150}
        accessibilityLabel={alt || undefined}
        onLoad={(e) => e.source.width && e.source.height && setRatio(e.source.width / e.source.height)}
      />
      {!!alt && (
        <Text variant="small" color="textMuted" align="center">
          {alt}
        </Text>
      )}
    </View>
  );
}

function List({ node, ctx, depth }: { node: Node; ctx: Ctx; depth: number }) {
  const ordered = node.type === 'ordered_list';
  const start = Number(node.attrs.start ?? 1) || 1;
  return (
    <View style={{ gap: 10 }}>
      {node.children
        .filter((c) => c.type === 'list_item')
        .map((item, j) => (
          <View key={j} style={styles.li}>
            {ordered ? (
              <View style={[styles.num, depth > 0 && styles.numNested]}>
                <Text variant="smallStrong" color="primary" style={{ fontSize: 13 }}>
                  {start + j}
                </Text>
              </View>
            ) : (
              <View style={[styles.bullet, depth > 0 && styles.bulletNested]} />
            )}
            <View style={{ flex: 1, gap: 8 }}>
              <Blocks nodes={item.children} ctx={ctx} depth={depth + 1} />
            </View>
          </View>
        ))}
    </View>
  );
}

function Table({ node, ctx }: { node: Node; ctx: Ctx }) {
  const rows: { head: boolean; cells: Node[] }[] = [];
  for (const section of node.children) {
    for (const tr of section.children) {
      if (tr.type === 'tr') rows.push({ head: section.type === 'thead', cells: tr.children });
    }
  }
  // Up to three columns fit a phone: they share its width and wrap. More scroll sideways, each at least 110 wide.
  const narrow = Math.max(0, ...rows.map((r) => r.cells.length)) <= 3;
  return (
    <ScrollView horizontal scrollEnabled={!narrow} showsHorizontalScrollIndicator={false} contentContainerStyle={{ flexGrow: 1 }}>
      <View style={styles.table}>
        {rows.map((r, i) => (
          <View key={i} style={[styles.tr, r.head && styles.thead, i === rows.length - 1 && { borderBottomWidth: 0 }]}>
            {r.cells.map((c, j) => (
              <View key={j} style={[styles.td, narrow && { minWidth: 0 }, j === r.cells.length - 1 && { borderRightWidth: 0 }]}>
                <Text variant={r.head ? 'captionStrong' : 'caption'} color={r.head ? 'primary' : palette.inkSoft}>
                  {inline(c.children[0]?.children ?? [])}
                </Text>
              </View>
            ))}
          </View>
        ))}
      </View>
    </ScrollView>
  );
}

function Blocks({ nodes, ctx, depth = 0 }: { nodes: Node[]; ctx: Ctx; depth?: number }) {
  return (
    <>
      {nodes.map((n, i) => {
        switch (n.type) {
          case 'heading': {
            const level = Number(n.tag.slice(1));
            return (
              <Text key={i} variant={level === 1 ? 'h3' : level === 2 ? 'h4' : 'title'} style={{ marginTop: depth ? 0 : 6 }}>
                {inline(n.children[0]?.children ?? [])}
              </Text>
            );
          }
          case 'paragraph':
            return <Paragraph key={i} node={n} ctx={ctx} />;
          case 'bullet_list':
          case 'ordered_list':
            return <List key={i} node={n} ctx={ctx} depth={depth} />;
          case 'blockquote':
            return (
              <View key={i} style={styles.quote}>
                <Blocks nodes={n.children} ctx={{ ...ctx, size: 'md' }} depth={depth + 1} />
              </View>
            );
          case 'fence':
          case 'code_block':
            return (
              <ScrollView key={i} horizontal showsHorizontalScrollIndicator={false} style={styles.codeBlock}>
                <RNText style={styles.codeText}>{n.content.replace(/\n$/, '')}</RNText>
              </ScrollView>
            );
          case 'hr':
            return <View key={i} style={styles.hr} />;
          case 'table':
            return <Table key={i} node={n} ctx={ctx} />;
          default:
            return null;
        }
      })}
    </>
  );
}

/** A post's body. `files`: key → link for its uploaded images and PDFs, from the API (Post.files). */
export function MarkdownBody({ markdown, files = {} }: { markdown: string; files?: Record<string, string> }) {
  const tree = useMemo(() => parseMarkdown(markdown), [markdown]);
  return (
    <FilesCtx.Provider value={files}>
      <View style={{ gap: 14 }}>
        <Blocks nodes={tree} ctx={{ files, size: 'lg' }} />
      </View>
    </FilesCtx.Provider>
  );
}

/** The body as plain text (reading time, search). */
export function markdownText(source: string) {
  const walk = (nodes: Node[]): string => nodes.map((n) => (n.content && !n.children.length ? n.content : walk(n.children))).join(' ');
  return walk(parseMarkdown(source));
}

const styles = StyleSheet.create({
  link: { color: palette.navy, textDecorationLine: 'underline', fontFamily: fontFamily.semibold },
  codeInline: { fontFamily: mono, fontSize: 13, backgroundColor: palette.divider, color: palette.navy },
  codeBlock: { backgroundColor: palette.divider, borderRadius: 12, padding: 12 },
  codeText: { fontFamily: mono, fontSize: 13, lineHeight: 19, color: palette.navy },
  image: { width: '100%', borderRadius: 14, backgroundColor: palette.line },
  file: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    padding: 12,
    borderRadius: 16,
    borderWidth: 1,
    borderColor: palette.line,
    backgroundColor: palette.white,
  },
  li: { flexDirection: 'row', gap: 10, alignItems: 'flex-start' },
  num: { width: 24, height: 24, borderRadius: 12, backgroundColor: palette.lime, alignItems: 'center', justifyContent: 'center' },
  numNested: { backgroundColor: palette.greenSoft },
  bullet: { width: 8, height: 8, borderRadius: 4, backgroundColor: palette.forest, marginTop: 8, marginHorizontal: 8 },
  bulletNested: { backgroundColor: 'transparent', borderWidth: 1.5, borderColor: palette.forest },
  quote: { borderLeftWidth: 4, borderLeftColor: palette.forest, backgroundColor: palette.greenSoft, borderRadius: 10, paddingVertical: 10, paddingHorizontal: 14, gap: 8 },
  hr: { height: 1, backgroundColor: palette.line, marginVertical: 6 },
  table: { borderWidth: 1, borderColor: palette.line, borderRadius: 12, overflow: 'hidden', minWidth: '100%' },
  tr: { flexDirection: 'row', borderBottomWidth: 1, borderBottomColor: palette.line },
  thead: { backgroundColor: palette.blueSoft },
  td: { flex: 1, minWidth: 110, paddingVertical: 8, paddingHorizontal: 10, borderRightWidth: 1, borderRightColor: palette.line },
});
