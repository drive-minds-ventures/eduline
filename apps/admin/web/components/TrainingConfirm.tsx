// Shared confirmation modal for destructive/important training actions (replaces jarring window.confirm popups).
// For fast 2-click confirmations on buttons (Next topic, Move level, Pass exam), reuse ConfirmButton from ./WorkList.
import { Modal } from './ui';
import { useAppT } from '../appText';
import { useTrainingT } from '../trainingText';

export { ConfirmButton } from './WorkList';

export function TrainingConfirmModal({
  open,
  title,
  message,
  confirmLabel,
  danger,
  busy,
  onConfirm,
  onClose,
}: {
  open: boolean;
  title?: string;
  message: string;
  confirmLabel?: string;
  danger?: boolean;
  busy?: boolean;
  onConfirm: () => void;
  onClose: () => void;
}) {
  const a = useAppT();
  const tr = useTrainingT();
  if (!open) return null;
  return (
    <Modal
      title={title || tr.ws.confirmTitle}
      size="sm"
      onClose={onClose}
      footer={
        <>
          <button type="button" className="btn" disabled={busy} onClick={onClose}>
            {a.cancel}
          </button>
          <button
            type="button"
            className={`btn ${danger ? 'btn-danger' : 'btn-primary'}`}
            disabled={busy}
            onClick={onConfirm}>
            {confirmLabel || tr.ws.confirmBtn}
          </button>
        </>
      }>
      <p style={{ margin: 0, lineHeight: 1.55 }}>{message}</p>
    </Modal>
  );
}
