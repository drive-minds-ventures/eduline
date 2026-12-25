import { useQuery } from '@tanstack/react-query';
import { REFUND_TYPE } from '../../shared/teams';
import { refundHidden } from '../../shared/perms';
import { api, qs } from '../api';
import { daysSince, type Me, type Row } from '../lib';
import { money, useMoney } from '../moneyText';
import { useOpenRecord } from './RecordView';
import { Card, type ListState } from './ui';

const REFUND_AMOUNT = 'UF_CRM_23_REFUND_AMOUNT', REFUND_CURRENCY = 'UF_CRM_23_CURRENCY', REFUND_KRW = '2927', REFUND_APPROVE = 'DT1080_71:CLIENT';

/** On a director's own front page: the refunds of their side that wait for a yes. Shown only when there are any. */
export function WaitingRefunds({ me }: { me: Me }) {
  const w = useMoney();
  const open = useOpenRecord();
  const query = qs({ team: 'mgmt', stage: REFUND_APPROVE, columns: [REFUND_AMOUNT, REFUND_CURRENCY, REFUND_TYPE].join(','), oldest: 1 });
  const q = useQuery({ queryKey: ['records', query], enabled: me.teams.some((x) => x.id === 'mgmt'), queryFn: () => api.get<{ rows: Row[] } & ListState>(`/api/records?${query}`), refetchInterval: 60_000 });
  const rows = (q.data?.rows || []).filter((r) => r.stageId === REFUND_APPROVE && !refundHidden(me.persona, r)).sort((a, b) => daysSince(b.movedTime) - daysSince(a.movedTime));
  if (!rows.length) return null;
  return (
    <Card title={`${w.waitingRefunds} · ${rows.length}`}>
      <ul className="pay-list">
        {rows.map((r) => {
          const n = Number(String(r.values?.[REFUND_AMOUNT] ?? '').split('|')[0]) || 0;
          return (
            <li key={r.id} className="pay-row">
              <div className="pay-who"><b>{r.contact?.name || r.title}</b><div className="muted small">{n ? money(n, String(r.values?.[REFUND_CURRENCY]) === REFUND_KRW ? 'KRW' : 'MNT') : w.noAmountYet} · {w.waitedDays(daysSince(r.movedTime))}</div></div>
              <button className="btn btn-sm" onClick={() => open(r)}>{w.openRefund}</button>
            </li>
          );
        })}
      </ul>
    </Card>
  );
}
