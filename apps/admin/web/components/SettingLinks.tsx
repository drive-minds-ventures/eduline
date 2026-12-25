// "Settings" on the screen they belong to: a small line of links, each opening that rule's own dialog. Only for those who
// may change it; a rule others can't change isn't offered.
import { useState } from 'react';
import { SlidersHorizontal } from 'lucide-react';
import { useT } from '../i18n';
import { inLang, useOrgSettings } from '../rules';
import { RuleDialog } from '../screens/Rules';

export function SettingLinks({ keys, label }: { keys: string[]; label: string }) {
  const { lang } = useT();
  const [open, setOpen] = useState<string | null>(null);
  const items = useOrgSettings().data?.items || [];
  const mine = keys.flatMap((k) => items.filter((s) => s.key === k && s.canEdit));
  if (!mine.length) return null;
  const setting = mine.find((s) => s.key === open);
  return (
    <p className="jset small muted"><SlidersHorizontal size={13} aria-hidden /> {label}:{' '}
      {mine.map((s) => <button key={s.key} type="button" className="link-btn" onClick={() => setOpen(s.key)}>{inLang(s.label, lang)}: {String(s.value)}{s.unit === '%' ? '%' : ''}</button>)}
      {setting && <RuleDialog setting={setting} onClose={() => setOpen(null)} />}
    </p>
  );
}
