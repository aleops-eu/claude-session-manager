import { useEffect, useRef, useState } from 'react';
import * as api from '../api';
import { tp, useT } from '../i18n';
import { displayName, formatDate, formatSize, shortPath } from '../table/model';
import Dialog, { errText, useApply, type Applied } from './Dialog';
import { canConfirm, initialChecked } from './gate';

export type AffectedMode = 'deleteData' | 'move';

export function sessionLabel(a: api.uiapi.AffectedDTO): string {
  return displayName(a) || a.short || a.id;
}

/** `./sub` for a session in a folder nested below the plan root, else ''. */
function nested(root: string, planRoot: string): string {
  const p = planRoot.replace(/[\\/]+$/, '');
  if (root.length > p.length && root.startsWith(p) && (root[p.length] === '/' || root[p.length] === '\\')) {
    return '.' + root.slice(p.length).replace(/\\/g, '/');
  }
  return '';
}

interface Props {
  mode: AffectedMode;
  plan: api.uiapi.PlanDTO | null;
  /** Initial error to show when planning failed. */
  planError?: string;
  home: string;
  /** Move only: the destination can be edited and picked. */
  editablePath?: boolean;
  currentRoot?: string;
  /** Re-plans after a path change or a failed Apply (plans are single-use). */
  replan: (newRoot: string) => Promise<api.uiapi.PlanDTO>;
  /** Move only: the session's current folder (shown as From; planning starts once the path differs). */
  fromRoot?: string;
  /** Position in a sequence, e.g. "2/3". */
  progress?: string;
  /** Overrides for reuse by restore. */
  title?: string;
  confirmLabel?: string;
  onSkip?: () => void;
  onCancel: () => void;
  onDone: (r: Applied) => void;
  onRefresh: () => void;
}

export default function AffectedDialog({
  mode,
  plan: initialPlan,
  planError: initialError = '',
  home,
  editablePath = false,
  currentRoot = '',
  fromRoot,
  replan,
  progress,
  title: titleOverride,
  confirmLabel,
  onSkip,
  onCancel,
  onDone,
  onRefresh,
}: Props) {
  const t = useT();
  const [plan, setPlan] = useState(initialPlan);
  const [planError, setPlanError] = useState(initialError);
  const [path, setPath] = useState(initialPlan?.newRoot ?? '');
  // The destination the current plan was made for; confirm needs it to match the field.
  const [planFor, setPlanFor] = useState(initialPlan?.newRoot ?? '');
  const [planning, setPlanning] = useState(false);
  const [checked, setChecked] = useState<Set<string>>(() => (initialPlan ? initialChecked(initialPlan) : new Set()));
  const [memory, setMemory] = useState(false);
  const { busy, error, run, clearError } = useApply();
  const seq = useRef(0);

  const target = path.trim();
  const plannable = !editablePath || (target !== '' && target !== currentRoot);

  // Only the latest re-plan counts; acknowledgements never carry over to a new plan.
  const doReplan = (newRoot: string, pathDriven: boolean) => {
    const n = ++seq.current;
    setPlanning(true);
    return replan(newRoot).then(
      (p) => {
        if (n !== seq.current) return;
        setPlan(p);
        setPlanFor(newRoot);
        setPlanError('');
        if (pathDriven) clearError();
        setChecked(initialChecked(p));
        setPlanning(false);
      },
      (e) => {
        if (n !== seq.current) return;
        setPlan(null);
        setPlanFor(newRoot);
        setPlanError(errText(e));
        setPlanning(false);
      },
    );
  };

  // Editing the destination re-plans after a pause.
  useEffect(() => {
    if (!editablePath) return;
    if (!plannable) {
      seq.current++;
      setPlanning(false);
      setPlan(null);
      setPlanError('');
      setPlanFor('');
      return;
    }
    if (path === planFor) return;
    const h = setTimeout(() => doReplan(path, true), 300);
    return () => clearTimeout(h);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [path, editablePath, plannable]);

  const affected = plan?.affected ?? [];
  const blockers = plan?.blockers ?? [];
  const ok = plan !== null && !planning && (!editablePath || planFor === path) && canConfirm(plan, checked);
  const allChecked = affected.length > 0 && affected.every((a) => a.locked || checked.has(a.key));
  const isMove = mode === 'move';

  const toggle = (id: string) =>
    setChecked((prev) => {
      const next = new Set(prev);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  const selectAll = () => setChecked(new Set(affected.map((a) => a.key)));
  const choose = async () => {
    try {
      const dir = await api.chooseDirectory(t('move.chooseTitle'));
      if (dir) setPath(dir);
    } catch (e) {
      setPlanError(errText(e));
    }
  };

  const confirm = async () => {
    if (!plan || !ok || busy) return;
    const res = await run({
      planId: plan.id,
      consented: [...checked],
      includeMemory: !isMove && memory && plan.memoryDeletable,
    });
    if (res) {
      onDone(res);
      return;
    }
    // The plan is consumed whatever the outcome: refresh the table and re-plan.
    onRefresh();
    doReplan(path, false);
  };

  const rootShort = shortPath(fromRoot ?? plan?.root ?? '', home);
  const folderSizeText = plan?.folderSizePartial
    ? t('size.atLeast', { size: formatSize(plan.folderSize) })
    : formatSize(plan?.folderSize ?? 0);
  const title = titleOverride ?? (isMove ? t('move.title') : t('deleteData.title'));
  const others = affected.filter((a) => !a.locked).length;

  return (
    <Dialog
      title={progress ? `${title} (${progress})` : title}
      onCancel={onCancel}
      busy={busy}
      buttons={
        <>
          <button className="b" onClick={onCancel} disabled={busy}>
            {t('dlg.cancel')}
          </button>
          {onSkip && (
            <button className="b" onClick={onSkip} disabled={busy}>
              {t('dlg.skip')}
            </button>
          )}
          <button className="b" onClick={selectAll} disabled={busy || allChecked}>
            {t('dlg.selectAll')}
          </button>
          <button className={`b ${isMove ? 'pri' : 'red'}`} disabled={!ok || busy} onClick={confirm}>
            {confirmLabel ?? (isMove ? t('move.confirm') : tp('deleteData.confirm', affected.length))}
          </button>
        </>
      }
    >
      {isMove ? (
        <>
          <div className="sub">{t('move.from')}</div>
          <div className="mono">{rootShort}</div>
          {(editablePath || plan?.newRoot) && (
            <div className="sub" style={{ marginTop: 6 }}>
              {t('move.to')}
            </div>
          )}
          {editablePath ? (
            <div className="pathrow">
              <input className="p" aria-label={t('move.to')} value={path} onChange={(e) => setPath(e.target.value)} />
              <button className="b" onClick={choose}>
                {t('move.choose')}
              </button>
            </div>
          ) : (
            // A restored move-session has one destination per session (in the list).
            plan?.newRoot && <div className="mono">{shortPath(plan.newRoot, home)}</div>
          )}
        </>
      ) : (
        <>
          <div className="mono">{rootShort}</div>
          <div className="sub">{t('deleteData.note', { size: folderSizeText })}</div>
        </>
      )}

      {others > 0 && (
        <div className={isMove ? 'info' : 'warn'}>
          {isMove ? tp('move.others', affected.length) : tp('deleteData.others', others)}
        </div>
      )}
      {editablePath && !plannable && <div className="sub">{t('move.hint')}</div>}
      {blockers.length > 0 && (
        <div className="warn" role="alert">
          {blockers.map((b, i) => (
            <div key={i}>{b.reason}</div>
          ))}
        </div>
      )}
      {(planError || error) && (
        <div className="warn" role="alert">
          {planError || error}
        </div>
      )}

      {affected.length > 0 && (
        <div className="list">
          <div className={`row head ${isMove ? 'move' : ''}`}>
            <span />
            <span>{t('dlg.session')}</span>
            <span>{isMove ? t('move.newPath') : t('col.modified')}</span>
            <span>{isMove ? '' : t('col.size')}</span>
          </div>
          {affected.map((a) => {
            const sub = nested(a.root, plan!.root);
            return (
              <div key={a.key} className={`row ${a.locked ? 'locked' : ''}`}>
                <input
                  type="checkbox"
                  aria-label={sessionLabel(a)}
                  checked={a.locked || checked.has(a.key)}
                  disabled={a.locked || busy}
                  onChange={() => toggle(a.key)}
                />
                <span>
                  {sessionLabel(a)} {a.locked && <span className="sub">{t('dlg.selected')}</span>}
                  {sub && <div className="sub mono">↳ {sub}</div>}
                </span>
                <span className={isMove ? 'mono' : ''}>
                  {isMove ? shortPath(a.newRoot, home) : formatDate(a.modified)}
                </span>
                <span>{isMove ? '' : formatSize(a.size)}</span>
              </div>
            );
          })}
        </div>
      )}

      {!isMove && plan?.memoryDeletable && (
        <label className="chk-line">
          <input type="checkbox" checked={memory} onChange={(e) => setMemory(e.target.checked)} /> {t('delete.memory')}
        </label>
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
