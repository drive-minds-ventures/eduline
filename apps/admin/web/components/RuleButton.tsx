// "Edit the rule" on the screen a setting belongs to. Shows only to people who may change it.
import { useState } from 'react';
import { SlidersHorizontal } from 'lucide-react';
import { useOrgSettings } from '../rules';
import { useMoney } from '../moneyText';
import { RuleDialog } from '../screens/Rules';

export function RuleButton({ setting, label }: { setting: string; label?: string }) {
  const w = useMoney();
  const [open, setOpen] = useState(false);
  const s = useOrgSettings().data?.items.find((x) => x.key === setting);
  if (!s?.canEdit) return null;
  return (
    <>
      <button type="button" className="btn btn-sm btn-ghost" onClick={() => setOpen(true)}><SlidersHorizontal size={14} />{label || w.editRule}</button>
      {open && <RuleDialog setting={s} onClose={() => setOpen(false)} />}
    </>
  );
}
