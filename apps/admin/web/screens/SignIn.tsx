// Go API only: the sign-in screen. Staff sign in with Bitrix24, or with a code sent to their e-mail (STAFF_EMAIL_CODES,
// for when Bitrix24 goes); e-mail and password exist only in dev and demo setups. The API says which with
// /v1/auth/staff/methods. The session lives in httpOnly cookies.
import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useT } from '../i18n';
import logo from '../logo.svg';
import { bitrixSignInHref } from '../backend';

export function SignIn({ notStaff }: { notStaff?: boolean }) {
  const { t } = useT();
  const qc = useQueryClient();
  const params = new URLSearchParams(window.location.search);
  const next = params.get('next') || window.location.pathname.replace(/^\/admin/, '') || '/';
  const why = notStaff ? 'not_staff' : params.get('signin') || '';
  const methods = useQuery({
    queryKey: ['signin-methods'],
    queryFn: async () => (await fetch('/v1/auth/staff/methods')).json() as Promise<{ bitrix: boolean; password: boolean; emailCode?: boolean }>,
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
        <img className="brand-mark brand-mark-lg" src={logo} alt="" />
        <h1>{t.appName}</h1>
        {(why && t.signInWhy[why] || (methods.data?.bitrix && !methods.data?.emailCode)) && <p>{why && t.signInWhy[why] ? t.signInWhy[why] : t.signInLead}</p>}
        {methods.data?.emailCode && <EmailCode first={!methods.data?.bitrix} />}
        {methods.data?.bitrix && <a className={`btn ${methods.data?.emailCode ? '' : 'btn-primary'}`} href={bitrixSignInHref(next)}>{t.signInBitrix}</a>}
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

const post = (path: string, body: unknown) => fetch(path, {
  method: 'POST', credentials: 'same-origin',
  headers: { 'content-type': 'application/json', 'x-requested-with': 'eduline-admin' },
  body: JSON.stringify(body),
}).catch(() => null);

/** Sign-in with a code sent by e-mail: the e-mail first, then the code, one question at a time. */
function EmailCode({ first }: { first: boolean }) {
  const { t } = useT();
  const qc = useQueryClient();
  const [email, setEmail] = useState('');
  const [code, setCode] = useState('');
  const [sentTo, setSentTo] = useState('');
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState('');

  const send = async () => {
    setBusy(true); setFailed('');
    const res = await post('/v1/auth/staff/code', { email: email.trim() });
    setBusy(false);
    if (res?.ok) { setSentTo(email.trim()); setCode(''); return; }
    const body: any = await res?.json().catch(() => null);
    setFailed(body?.error?.message || t.errorGeneric);
  };
  const verify = async () => {
    setBusy(true); setFailed('');
    const res = await post('/v1/auth/staff/code/verify', { email: sentTo, code: code.trim() });
    setBusy(false);
    if (res?.ok) { await qc.invalidateQueries(); return; }
    const body: any = await res?.json().catch(() => null);
    setFailed(body?.error?.code === 'invalid_code' ? t.signInCodeBad : body?.error?.message || t.errorGeneric);
  };

  if (!sentTo) {
    return (
      <form className="signin-form" onSubmit={(e) => { e.preventDefault(); void send(); }}>
        <p className="muted small">{t.signInCodeLead}</p>
        <label className="form-row"><span className="form-label">{t.signInEmail}</span>
          <input type="email" autoComplete="username" required autoFocus={first} value={email} onChange={(e) => setEmail(e.target.value)} /></label>
        {failed && <p className="text-danger small" role="alert">{failed}</p>}
        <button className="btn btn-primary" disabled={busy}>{t.signInSendCode}</button>
      </form>
    );
  }
  return (
    <form className="signin-form" onSubmit={(e) => { e.preventDefault(); void verify(); }}>
      <p className="muted small" role="status">{t.signInCodeSent(sentTo)}</p>
      <label className="form-row"><span className="form-label">{t.signInCode}</span>
        <input inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} required autoFocus
          value={code} onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))} /></label>
      {failed && <p className="text-danger small" role="alert">{failed}</p>}
      <button className="btn btn-primary" disabled={busy || code.length !== 6}>{t.signInGo}</button>
      <div className="row-actions">
        <button type="button" className="btn btn-sm" disabled={busy} onClick={() => void send()}>{t.signInResend}</button>
        <button type="button" className="btn btn-sm" disabled={busy} onClick={() => { setSentTo(''); setFailed(''); }}>{t.signInOtherEmail}</button>
      </div>
    </form>
  );
}
