// The controls every "Make it yours" tab is made of, so all of them look and work the same.
import { useId, type CSSProperties, type ReactNode } from 'react';
import { Check, ChevronRight } from 'lucide-react';

/** A titled group of choices. */
export function Group({ title, hint, children }: { title: ReactNode; hint?: ReactNode; children: ReactNode }) {
  return <section className="cz-group"><h3>{title}</h3>{hint && <p className="cz-hint">{hint}</p>}{children}</section>;
}
/** The detailed controls, folded. */
export function More({ label, children }: { label: string; children: ReactNode }) {
  return <details className="cz-more"><summary><ChevronRight size={16} aria-hidden />{label}</summary><div className="cz-more-body">{children}</div></details>;
}
/** Picture choices: one is on. */
export function Tiles<T extends string>({ label, value, options, onChange, min = 116 }: {
  label: string; value: T; options: { value: T; label: ReactNode; art?: ReactNode }[]; onChange: (v: T) => void; min?: number;
}) {
  return (
    <div className="cz-tiles" role="radiogroup" aria-label={label} style={{ '--cz-min': `${min}px` } as CSSProperties}>
      {options.map((o) => (
        <button key={o.value} type="button" role="radio" aria-checked={o.value === value} className={`cz-tile ${o.value === value ? 'on' : ''}`} onClick={() => onChange(o.value)}>
          {o.art && <span className="cz-art" aria-hidden>{o.art}</span>}<span className="cz-tile-label">{o.label}</span>
          {o.value === value && <Check size={14} className="cz-tick" aria-hidden />}
        </button>
      ))}
    </div>
  );
}
/** A line with a label and a short list of words to pick from. */
export function Pick<T extends string>({ label, hint, value, options, onChange }: { label: ReactNode; hint?: ReactNode; value: T; options: { value: T; label: ReactNode }[]; onChange: (v: T) => void }) {
  const id = useId();
  return (
    <div className="cz-line"><span className="cz-line-text" id={id}>{label}{hint && <small>{hint}</small>}</span>
      <span className="cz-pick" role="radiogroup" aria-labelledby={id}>
        {options.map((o) => <button key={o.value} type="button" role="radio" aria-checked={o.value === value} className={o.value === value ? 'on' : ''} onClick={() => onChange(o.value)}>{o.label}</button>)}
      </span>
    </div>
  );
}
/** A line with an on/off switch. */
export function Toggle({ label, hint, value, onChange, disabled }: { label: ReactNode; hint?: ReactNode; value: boolean; onChange: (v: boolean) => void; disabled?: boolean }) {
  return (
    <label className={`cz-line cz-toggle ${disabled ? 'disabled' : ''}`}><span className="cz-line-text">{label}{hint && <small>{hint}</small>}</span>
      <span className="switch"><input type="checkbox" role="switch" checked={value} disabled={disabled} onChange={(e) => onChange(e.target.checked)} /><span /></span>
    </label>
  );
}
