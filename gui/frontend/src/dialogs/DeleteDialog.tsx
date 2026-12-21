import { useEffect, useState } from 'react';
import * as api from '../api';
import { tp, useT } from '../i18n';
import { formatSize } from '../table/model';
import Dialog, { errText, useApply, type Applied } from './Dialog';
import { canConfirm } from './gate';
import { sessionLabel } from './AffectedDialog';

interface Props {
  ids: string[];
  onCancel: () => void;
  onDone: (r: Applied) => void;
  onRefresh: () => void;
}

/** Delete sessions from Claude's storage; the project folder is untouched. */
export default function DeleteDialog({ ids, onCancel, onDone, onRefresh }: Props) {
  const t = useT();
  const [plan, setPlan] = useState<api.uiapi.PlanDTO | null>(null);
  const [planError, setPlanError] = useState('');
  const [memory, setMemory] = useState(false);
  const { busy, error, run } = useApply();

  const load = () =>
    api
      .PlanDelete(ids)
      .then((p) => {
        setPlan(p);
        setPlanError('');
      })
      .catch((e) => {
        setPlan(null);
        setPlanError(errText(e));
      });
  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const affected = plan?.affected ?? [];
  const total = affected.reduce((n, a) => n + a.size, 0);
  const ok = plan !== null && canConfirm(plan, new Set(affected.map((a) => a.key)));

  const confirm = async () => {
    if (!plan || !ok || busy) return;
    const res = await run({ planId: plan.id, includeMemory: memory && plan.memoryDeletable, consented: affected.map((a) => a.key) });
    if (res) onDone(res);
    else {
      onRefresh();
      load();
    }
  };

  const title =
    affected.length === 1 ? t('delete.titleOne', { name: sessionLabel(affected[0]) }) : tp('delete.titleMany', affected.length || ids.length);

  return (
    <Dialog
      title={title}
      onCancel={onCancel}
      busy={busy}
      buttons={
        <>
          <button className="b" onClick={onCancel} disabled={busy}>
            {t('dlg.cancel')}
          </button>
          <button className="b red" disabled={!ok || busy} onClick={confirm}>
            {t('delete.confirm')}
          </button>
        </>
      }
    >
      <div className="sub">{t('delete.note', { size: formatSize(total) })}</div>
      {affected.length > 1 && (
        <ul className="plain">
          {affected.map((a) => (
            <li key={a.key}>{sessionLabel(a)}</li>
          ))}
        </ul>
      )}
      {plan?.memoryDeletable && (
        <label className="chk-line">
          <input type="checkbox" checked={memory} onChange={(e) => setMemory(e.target.checked)} /> {t('delete.memory')}
        </label>
      )}
      {(plan?.blockers ?? []).length > 0 && <div className="warn">{plan!.blockers.map((b) => b.reason).join('\n')}</div>}
      {(planError || error) && <div className="warn">{planError || error}</div>}
      {(plan?.warnings ?? []).length > 0 && <div className="info">{plan!.warnings.join('\n')}</div>}
    </Dialog>
  );
}
