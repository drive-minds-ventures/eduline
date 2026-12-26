// Where a handed-over Facebook or Instagram chat shows up outside the customer centre: a button on the student's card, a
// few lines on the consultant's home when someone wrote, and (test servers only) the button that makes a person write.
import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ChevronRight, FlaskConical, MessageCircle } from 'lucide-react';
import type { SocialThreadLine } from '@eduline/api';
import { api } from '../../api';
import { useMe } from '../../lib';
import type { Side } from '../../customers';
import { useCustomersText } from '../../customersText';
import { useSocialThreads } from '../../social';
import { useSocialText } from '../../socialText';
import { Avatar, Card, Modal, Segmented, useToast } from '../ui';
import { SocialThread } from './SocialThread';

function ThreadWindow({ line, onClose }: { line: SocialThreadLine; onClose: () => void }) {
  const x = useSocialText();
  const qc = useQueryClient();
  const close = () => { qc.invalidateQueries({ queryKey: ['social', 'threads'] }); onClose(); };
  return <Modal title={`${line.name || x.channel[line.channel]} · ${x.channel[line.channel]}`} onClose={close}><SocialThread id={line.id} onDeleted={close} /></Modal>;
}

/** On a student's card: their chats with our pages; nothing when there are none or the person may not read them. */
export function SocialOnCard({ contactId }: { contactId: number | null | undefined }) {
  const x = useSocialText();
  const on = !!useMe().data?.config.social;
  const list = useSocialThreads(on && !!contactId, contactId).data?.items || [];
  const [open, setOpen] = useState<SocialThreadLine | null>(null);
  if (!on || !contactId || !list.length) return null;
  return (
    <div className="social-card">
      {list.map((t) => (
        <button key={t.id} type="button" className="btn btn-sm" onClick={() => setOpen(t)}>
          <MessageCircle size={15} aria-hidden /> {x.openThread(x.channel[t.channel])}{t.unread && <span className="count count-alert">{x.unread}</span>}
        </button>
      ))}
      {open && <ThreadWindow line={open} onClose={() => setOpen(null)} />}
    </div>
  );
}

/** On the consultant's home: only when one of their own students wrote. */
export function SocialWaiting() {
  const x = useSocialText();
  const on = !!useMe().data?.config.social;
  const list = (useSocialThreads(on).data?.items || []).filter((t) => t.unread);
  const [open, setOpen] = useState<SocialThreadLine | null>(null);
  if (!on || (!list.length && !open)) return null;
  return (
    <>
      {list.length > 0 && (
        <Card title={x.newFrom} count={list.length} flush>
          <ul className="social-lines">
            {list.map((t) => (
              <li key={t.id}><button type="button" onClick={() => setOpen(t)}>
                <Avatar name={t.name || x.channel[t.channel]} size={36} />
                <span className="cc-who"><b>{t.name || x.channel[t.channel]}</b><span className="muted small">{x.channel[t.channel]} · {t.lastText}</span></span>
                <ChevronRight size={18} aria-hidden />
              </button></li>
            ))}
          </ul>
        </Card>
      )}
      {open && <ThreadWindow line={open} onClose={() => setOpen(null)} />}
    </>
  );
}

/** Test servers only: someone made up writes to a page. */
export function DemoChat({ side }: { side: Side }) {
  const x = useSocialText();
  const c = useCustomersText();
  const toast = useToast();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [channel, setChannel] = useState<'facebook' | 'instagram'>('facebook');
  const [name, setName] = useState('Болор');
  const [text, setText] = useState('');
  const send = useMutation({
    mutationFn: () => api.post('/api/social/demo', { side, channel, name, text: text.trim() || x.demoSay }),
    onSuccess: () => { toast(x.demoSent); setOpen(false); setText(''); setTimeout(() => qc.invalidateQueries({ queryKey: ['customers'] }), 1500); },
    onError: (e) => toast(e.message, 'error'),
  });
  return (
    <>
      <button className="btn btn-ghost" onClick={() => setOpen(true)}><FlaskConical size={16} aria-hidden /> {x.demo}</button>
      {open && (
        <Modal title={x.demo} size="sm" onClose={() => setOpen(false)} footer={<button className="btn btn-primary" disabled={send.isPending} onClick={() => send.mutate()}>{x.send}</button>}>
          <div className="stack">
            <p className="muted small">{x.demoHint} {c.side[side]}</p>
            <Segmented value={channel} onChange={setChannel} options={[{ value: 'facebook', label: x.channel.facebook }, { value: 'instagram', label: x.channel.instagram }]} />
            <label className="form-row"><span className="form-label">{x.demoName}</span><input value={name} maxLength={80} onChange={(e) => setName(e.target.value)} /></label>
            <label className="form-row"><span className="form-label">{x.demoText}</span><textarea rows={3} value={text} maxLength={1000} placeholder={x.demoSay} onChange={(e) => setText(e.target.value)} /></label>
          </div>
        </Modal>
      )}
    </>
  );
}
