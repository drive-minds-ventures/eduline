// Go API only: the sign-in screen. Staff sign in with Bitrix24; e-mail and password exist only in dev and
// demo setups (the API says which with /v1/auth/staff/methods). The session lives in httpOnly cookies.
import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useT } from '../i18n';
import { bitrixSignInHref } from '../backend';

export function SignIn({ notStaff }: { notStaff?: boolean }) {
  const { t } = useT();
  const qc = useQueryClient();
  const params = new URLSearchParams(window.location.search);
  const next = params.get('next') || window.location.pathname.replace(/^\/admin/, '') || '/';
  const why = notStaff ? 'not_staff' : params.get('signin') || '';
  const methods = useQuery({
    queryKey: ['signin-methods'],
    queryFn: async () => (await fetch('/v1/auth/staff/methods')).json() as Promise<{ bitrix: boolean; password: boolean }>,
  });
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState('');

  const login = async () => {
    setBusy(true); setFailed('');
    const res = await fetch('/v1/auth/staff/login', {
      method: 'POST', credentials: 'same-origin',
      headers: { 'content-type': 'application/json', 'x-requested-with': 'eduline-admin' },
      body: JSON.stringify({ email: email.trim(), password }),
    }).catch(() => null);
    setBusy(false);
    if (res?.ok) { await qc.invalidateQueries(); return; }
    const body: any = await res?.json().catch(() => null);
    setFailed(body?.error?.code === 'not_staff' ? t.signInWhy.not_staff : body?.error?.message || t.errorGeneric);
  };

  return (
    <div className="center">
      <div className="signin-box">
        <span className="brand-mark brand-mark-lg">E</span>
        <h1>{t.appName}</h1>
        <p>{why && t.signInWhy[why] ? t.signInWhy[why] : t.signInLead}</p>
        {methods.data?.bitrix && <a className="btn btn-primary" href={bitrixSignInHref(next)}>{t.signInBitrix}</a>}
        {methods.data?.password && (
          <form className="signin-form" onSubmit={(e) => { e.preventDefault(); void login(); }}>
            <p className="muted small">{t.signInPassword}</p>
            <label className="form-row"><span className="form-label">{t.signInEmail}</span>
              <input type="email" autoComplete="username" required value={email} onChange={(e) => setEmail(e.target.value)} /></label>
            <label className="form-row"><span className="form-label">{t.signInPass}</span>
              <input type="password" autoComplete="current-password" required value={password} onChange={(e) => setPassword(e.target.value)} /></label>
            {failed && <p className="text-danger small" role="alert">{failed}</p>}
            <button className="btn" disabled={busy}>{t.signInGo}</button>
          </form>
        )}
      </div>
    </div>
  );
}
