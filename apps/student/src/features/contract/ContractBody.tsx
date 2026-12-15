import * as WebBrowser from 'expo-web-browser';
import { Download, ExternalLink, FileText } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';

import type { Contract } from '@eduline/api';

import { client } from '@/lib/auth';
import { palette } from '@/theme';
import { Button, Card, IconTile, Tag, Text } from '@/ui';

/**
 * The contract itself, for the student (/contract) and the parent (/guardian/contract/[id]). Either the document
 * Bitrix24 generated for the deal (a PDF the API serves, opened in the in-app browser) or the app's own text in
 * sections. onOpen: the reader opened the PDF (signing waits for it).
 */
export function ContractBody({ contract, onOpen }: { contract: Contract; onOpen?: () => void }) {
  if (contract.documentUrl) {
    // A path on our API whose signed token is the key (the in-app browser can't send ours); it lasts an hour and
    // the screen reloads it on every visit.
    const url = absolute(contract.documentUrl);
    return (
      <Card padding={18} style={{ gap: 14 }}>
        <View style={styles.titleRow}>
          <IconTile icon={FileText} bg={palette.blueSoft} fg={palette.navy} size={44} />
          <View style={{ flex: 1, gap: 2 }}>
            <Text variant="h3">{contract.title}</Text>
            <Text variant="small" color="textMuted">
              PDF · Eduline-ийн бэлтгэсэн гэрээ
            </Text>
          </View>
        </View>
        <Text variant="body" color="textMuted">
          Гэрээгээ нээж, бүх хуудсыг анхааралтай уншина уу.
        </Text>
        <Button
          label="Гэрээ нээх"
          variant="outline"
          iconLeft={ExternalLink}
          onPress={() => {
            onOpen?.();
            void WebBrowser.openBrowserAsync(url);
          }}
        />
      </Card>
    );
  }

  return (
    <Card padding={18} style={{ gap: 14 }}>
      <View style={styles.titleRow}>
        <Text variant="h3" style={{ flex: 1 }}>
          {contract.title}
        </Text>
        {contract.draft && <Tag label="Төсөл" tone="warning" size="sm" />}
      </View>
      {contract.sections.map((s) => (
        <View key={s.heading} style={{ gap: 6 }}>
          <Text variant="bodyBold">{s.heading}</Text>
          {s.paragraphs.map((p, i) => (
            <Text key={i} variant="body" color="text">
              {p}
            </Text>
          ))}
        </View>
      ))}
      <Text variant="small" color="textMuted">
        Хувилбар {contract.version}
      </Text>
    </Card>
  );
}

/** Our API's path for a document link (documentUrl, signedDocumentUrl) as a full URL. */
function absolute(url: string) {
  return url.startsWith('/') ? client.baseUrl + url : url;
}

/**
 * The signed copy as one PDF: the contract, then a signature page and an audit page (who signed, when, from where).
 * The API builds it shortly after each signature, so it can be missing for a moment after signing.
 */
export function SignedCopyButton({ url }: { url?: string }) {
  if (!url) return null;
  return (
    <Button
      label="Гарын үсэгтэй хувийг нээх"
      variant="outline"
      iconLeft={Download}
      onPress={() => void WebBrowser.openBrowserAsync(absolute(url))}
    />
  );
}

const styles = StyleSheet.create({
  titleRow: { flexDirection: 'row', alignItems: 'center', gap: 12 },
});
