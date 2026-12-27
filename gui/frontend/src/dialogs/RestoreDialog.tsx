import { useState } from 'react';
import * as api from '../api';
import { useT } from '../i18n';
import AffectedDialog from './AffectedDialog';
import Dialog, { errText, useApply, type Applied } from './Dialog';
import { canConfirm } from './gate';

interface Props {
  backupId: string;
  plan: api.uiapi.PlanDTO | null;
  planError: string;
  home: string;
  onCancel: () => void;
  onDone: (r: Applied) => void;
  onRefresh: () => void;
}

/**
 * Confirms undoing a backup. A restored move (or move-session) lists the affected sessions in
 * the shared AffectedDialog; restoring a delete has nothing to tick, so it
 * shows the plan's blockers and warnings only.
 */
export default function RestoreDialog({ backupId, plan: initial, planError: initialError, home, onCancel, onDone, onRefresh }: Props) {
  const t = useT();
  const replan = () => api.PlanRestore(backupId);
  if (initial?.op === 'restore-move' || initial?.op === 'restore-move-session') {
    return (
      <AffectedDialog
        mode="move"
        plan={initial}
        home={home}
        title={t('restore.title')}
        confirmLabel={t('backups.restore')}
        replan={replan}
        onCancel={onCancel}
        onDone={onDone}
        onRefresh={onRefresh}
      />
    );
  }
  return <SimpleRestore initial={initial} initialError={initialError} replan={replan} onCancel={onCancel} onDone={onDone} onRefresh={onRefresh} />;
}

function SimpleRestore({
  initial,
  initialError,
  replan,
  onCancel,
  onDone,
  onRefresh,
}: {
  initial: api.uiapi.PlanDTO | null;
  initialError: string;
  replan: () => Promise<api.uiapi.PlanDTO>;
  onCancel: () => void;
  onDone: (r: Applied) => void;
  onRefresh: () => void;
}) {
  const t = useT();
  const [plan, setPlan] = useState(initial);
  const [planError, setPlanError] = useState(initialError);
  const { busy, error, run } = useApply();
  const ok = plan !== null && canConfirm(plan, new Set());

  const confirm = async () => {
    if (!plan || !ok || busy) return;
    const res = await run({ planId: plan.id, consented: [] });
    if (res) {
      onDone(res);
      return;
    }
    // The plan is single-use: refresh and plan again.
    onRefresh();
    setPlan(null);
    setPlanError('');
    replan().then(
      (p) => {
        setPlan(p);
        setPlanError('');
      },
      (e) => {
        setPlan(null);
        setPlanError(errText(e));
      },
    );
  };

  return (
    <Dialog
      title={t('restore.title')}
      onCancel={onCancel}
      busy={busy}
      buttons={
        <>
          <button className="b" onClick={onCancel} disabled={busy}>
            {t('dlg.cancel')}
          </button>
          <button className="b pri" disabled={!ok || busy} onClick={confirm}>
            {t('backups.restore')}
          </button>
        </>
      }
    >
      {plan?.op === 'restore-delete-data' && <div className="warn">{t('restore.deleteDataWarning')}</div>}
      {(plan?.blockers ?? []).length > 0 && (
        <div className="warn" role="alert">
          {plan!.blockers.map((b, i) => (
            <div key={i}>{b.reason}</div>
          ))}
        </div>
      )}
      {(planError || error) && (
        <div className="warn" role="alert">
          {planError || error}
        </div>
      )}
      {(plan?.warnings ?? []).length > 0 && (
        <div className="info">
          {plan!.warnings.map((w, i) => (
            <div key={i}>{w}</div>
          ))}
        </div>
      )}
    </Dialog>
  );
}
