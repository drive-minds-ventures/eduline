// A message someone hasn't finished: kept per account and chat in this tab until it is sent or they sign out.
import { useEffect, useRef, useState } from 'react';
import { useMe } from '../lib';

const PRE = 'et_draft:';
const key = (email: string, chat: string) => `${PRE}${email}:${chat}`;
const read = (k: string) => { try { return sessionStorage.getItem(k) || ''; } catch { return ''; } };
const write = (k: string, v: string) => { try { if (v) sessionStorage.setItem(k, v); else sessionStorage.removeItem(k); } catch { /* private mode */ } };

export function clearDrafts() {
  try { for (const k of Object.keys(sessionStorage)) if (k.startsWith(PRE)) sessionStorage.removeItem(k); } catch { /* ignore */ }
}
const GONE = 'et_signed_out';
/** Signing out: this tab's drafts and every other tab's. */
export function forgetDrafts() {
  clearDrafts();
  // The next sign-in in this tab counts as opening the dashboard again (shell/start.ts)
  try { for (const k of Object.keys(sessionStorage)) if (k.startsWith('et_started_')) sessionStorage.removeItem(k); } catch { /* ignore */ }
  try { localStorage.setItem(GONE, String(Date.now())); } catch { /* ignore */ }
}
if (typeof window !== 'undefined') window.addEventListener('storage', (e) => { if (e.key === GONE) clearDrafts(); });

/** The unfinished message of one chat. `sent(text)` clears it when it still says what was sent, also after the
 *  person moved on to another chat. */
export function useDraft(chat: string) {
  const email = useMe().data?.actual.email || '';
  const k = key(email, chat);
  const [state, set] = useState(() => ({ k, text: read(k) }));
  const text = state.k === k ? state.text : read(k);
  useEffect(() => { set((s) => (s.k === k ? s : { k, text: read(k) })); }, [k]);
  const at = useRef(k); at.current = k;
  const save = (next: string) => { write(k, next); set({ k, text: next }); };
  const sent = (was: string) => { if (read(k) === was) write(k, ''); if (at.current === k) set((s) => (s.k === k && s.text === was ? { k, text: '' } : s)); };
  return { text, save, sent };
}
