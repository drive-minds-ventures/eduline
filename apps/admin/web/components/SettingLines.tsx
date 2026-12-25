// A few settings (Settings → Rules) on the screen they belong to: what each says now, and a button to change it for
// those who may.
import { useState } from 'react';
import type { OrgSetting } from '@eduline/api';
import { useT } from '../i18n';
import { inLang, useOrgSettings } from '../rules';
import { useRulesText } from '../rulesText';
import { RuleDialog, useShow } from '../screens/Rules';

export function SettingLines({ keys, hints = false }: { keys: string[]; hints?: boolean }) {
  const { lang } = useT();
  const w = useRulesText();
  const show = useShow();
  const items = useOrgSettings().data?.items;
  const [editing, setEditing] = useState<OrgSetting | null>(null);
  const rows = keys.map((k) => items?.find((s) => s.key === k)).filter((s): s is OrgSetting => !!s);
  if (!rows.length) return null;
  return (
    <>
      <ul className="setting-lines">
        {rows.map((s) => (
          <li key={s.key}>
            <span className="setting-name">{inLang(s.label, lang)}{hints && inLang(s.hint, lang) && <span className="muted small">{inLang(s.hint, lang)}</span>}</span>
            <b>{show(s, s.value)}</b>
            {s.canEdit && <button className="btn btn-ghost btn-sm" aria-label={`${w.edit}: ${inLang(s.label, lang)}`} onClick={() => setEditing(s)}>{w.edit}</button>}
          </li>
        ))}
      </ul>
      {editing && <RuleDialog setting={editing} onClose={() => setEditing(null)} />}
    </>
  );
}
