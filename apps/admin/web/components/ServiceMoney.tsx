// Service money on the pages of those who handle it (accounting, directors): amounts to confirm, and application fees that
// came in and the university hasn't got. Kept apart from the contract fees below it. Nothing shows while there is none.
import { useServicesWaiting } from '../journey';
import { useJT } from '../journeyText';
import { useOpenRecord } from './RecordView';
import { MONEY_PAGE, ServiceLine } from './ServiceParts';
import { Card } from './ui';

export function ServiceMoney() {
  const j = useJT();
  const open = useOpenRecord();
  const d = useServicesWaiting().data;
  if (!d) return null;
  const list = (title: string, hint: string, rows: typeof d.confirm) => rows.length > 0 && (
    <Card title={title} count={rows.length} flush>
      <p className="queue-summary">{hint}</p>
      <div className="jlines jlines-card">
        {rows.map((s) => <ServiceLine key={s.id} s={s} rights={MONEY_PAGE}
          title={<><button type="button" className="fu-name" onClick={() => open({ entityTypeId: s.entityTypeId, id: s.itemId })}>{s.student}</button> <span className="muted">{j.kind[s.kind]}</span></>} />)}
      </div>
    </Card>
  );
  return <>{list(j.moneyTitle, j.moneyHint, d.confirm)}{list(j.payTitle, j.payHint, d.pay)}</>;
}
