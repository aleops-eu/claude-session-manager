import { useEffect, useState } from 'react';
import * as api from '../api';
import { useT } from '../i18n';
import AffectedDialog from './AffectedDialog';
import Dialog, { errText, type Applied } from './Dialog';

interface Common {
  home: string;
  onCancel: () => void;
  onDone: (r: Applied) => void;
  onRefresh: () => void;
}

function lockedIds(p: api.uiapi.PlanDTO): string[] {
  return (p.affected ?? []).filter((a) => a.locked).map((a) => a.id);
}

/** Single-session move: plans with the current folder, then re-plans as the path changes. */
export function MoveDialog({ id, currentRoot, ...c }: Common & { id: string; currentRoot: string }) {
  const [state, setState] = useState<{ plan: api.uiapi.PlanDTO | null; error: string } | null>(null);
  useEffect(() => {
    api.PlanMove(id, currentRoot).then(
      (plan) => setState({ plan, error: '' }),
      (e) => setState({ plan: null, error: errText(e) }),
    );
  }, [id, currentRoot]);
  if (!state) return null;
  return (
    <AffectedDialog
      {...c}
      mode="move"
      editablePath
      plan={state.plan}
      planError={state.error}
      replan={(root) => api.PlanMove(id, root)}
    />
  );
}

/** Delete with data for one or many sessions: one confirmation per project folder. */
export function DeleteDataDialog({ ids, onDone, onCancel, ...c }: Common & { ids: string[] }) {
  const [plans, setPlans] = useState<api.uiapi.PlanDTO[] | null>(null);
  const [error, setError] = useState('');
  useEffect(() => {
    api.PlanDeleteWithData(ids).then(setPlans, (e) => {
      setPlans([]);
      setError(errText(e));
    });
  }, [ids]);
  return <Sequence kind="deleteData" plans={plans} error={error} onDone={onDone} onCancel={onCancel} {...c} replanFor={(p) => () => api.PlanDeleteWithData(lockedIds(p)).then((r) => r[0])} />;
}

/** Bulk move: choose a parent folder, then confirm each planned move in turn. */
export function MoveIntoDialog({ ids, onDone, onCancel, ...c }: Common & { ids: string[] }) {
  const t = useT();
  const [parent, setParent] = useState('');
  const [plans, setPlans] = useState<api.uiapi.PlanDTO[] | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const choose = async () => {
    try {
      const dir = await api.chooseDirectory(t('move.chooseTitle'));
      if (dir) setParent(dir);
    } catch (e) {
      setError(errText(e));
    }
  };
  const start = async () => {
    setBusy(true);
    setError('');
    try {
      setPlans(await api.PlanMoveInto(ids, parent.trim()));
    } catch (e) {
      setError(errText(e));
    } finally {
      setBusy(false);
    }
  };

  if (plans === null) {
    return (
      <Dialog
        title={t('moveInto.title')}
        onCancel={onCancel}
        buttons={
          <>
            <button className="b" onClick={onCancel}>
              {t('dlg.cancel')}
            </button>
            <button className="b pri" disabled={parent.trim() === '' || busy} onClick={start}>
              {t('dlg.next')}
            </button>
          </>
        }
      >
        <div className="sub">{t('moveInto.parent')}</div>
        <div className="pathrow">
          <input className="p" aria-label={t('moveInto.parent')} value={parent} onChange={(e) => setParent(e.target.value)} />
          <button className="b" onClick={choose}>
            {t('move.choose')}
          </button>
        </div>
        {error && <div className="warn">{error}</div>}
      </Dialog>
    );
  }
  return (
    <Sequence
      kind="move"
      plans={plans}
      error={error}
      onDone={onDone}
      onCancel={onCancel}
      {...c}
      replanFor={(p) => () => api.PlanMoveInto(lockedIds(p), parent.trim()).then((r) => r[0])}
    />
  );
}

interface SeqProps extends Common {
  kind: 'deleteData' | 'move';
  plans: api.uiapi.PlanDTO[] | null;
  error: string;
  replanFor: (p: api.uiapi.PlanDTO) => () => Promise<api.uiapi.PlanDTO>;
}

/** Walks the plans one at a time; the combined result is reported at the end. */
function Sequence({ kind, plans, error, replanFor, home, onCancel, onDone, onRefresh }: SeqProps) {
  const [index, setIndex] = useState(0);
  const [acc, setAcc] = useState<Applied[]>([]);

  if (plans === null) return null;
  if (plans.length === 0) {
    return <AffectedDialog mode={kind} plan={null} planError={error} home={home} replan={() => Promise.reject(new Error(error))} onCancel={onCancel} onDone={onDone} onRefresh={onRefresh} />;
  }
  const finish = (all: Applied[]) => {
    if (all.length === 0) onCancel();
    else onDone({ backupId: all.map((a) => a.backupId).filter(Boolean).join(', '), warnings: all.flatMap((a) => a.warnings) });
  };
  const advance = (all: Applied[]) => {
    if (index + 1 >= plans.length) finish(all);
    else {
      setAcc(all);
      setIndex(index + 1);
    }
  };
  const plan = plans[index];
  return (
    <AffectedDialog
      key={plan.id}
      mode={kind}
      plan={plan}
      home={home}
      progress={plans.length > 1 ? `${index + 1}/${plans.length}` : undefined}
      replan={replanFor(plan)}
      onSkip={plans.length > 1 ? () => advance(acc) : undefined}
      onCancel={() => (acc.length > 0 ? finish(acc) : onCancel())}
      onDone={(r) => advance([...acc, r])}
      onRefresh={onRefresh}
    />
  );
}
