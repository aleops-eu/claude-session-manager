import { useEffect, useRef, useState } from 'react';
import * as api from '../api';
import { useT } from '../i18n';
import { shortPath } from '../table/model';
import { sessionLabel } from './AffectedDialog';
import Dialog, { errText, useApply, type Applied } from './Dialog';

export interface MoveSessionItem {
  key: string;
  label: string;
  root: string;
}

interface Props {
  ids: string[];
  /** The selected sessions as shown before a plan exists. */
  sessions: MoveSessionItem[];
  home: string;
  onCancel: () => void;
  onDone: (r: Applied) => void;
  onRefresh: () => void;
}

/**
 * Re-homes sessions to an existing folder: only Claude Code's records change,
 * nothing on disk is moved. Every folder change re-plans; only the latest plan
 * counts and Move needs a plan made for the folder in the field.
 */
export default function MoveSessionDialog({ ids, sessions, home, onCancel, onDone, onRefresh }: Props) {
  const t = useT();
  const [path, setPath] = useState('');
  const [plan, setPlan] = useState<api.uiapi.PlanDTO | null>(null);
  const [planFor, setPlanFor] = useState('');
  const [planError, setPlanError] = useState('');
  const [planning, setPlanning] = useState(false);
  const { busy, error, run, clearError } = useApply();
  const seq = useRef(0);

  const doReplan = (dest: string, pathDriven: boolean) => {
    const n = ++seq.current;
    setPlanning(true);
    return api.PlanMoveSession(ids, dest).then(
      (p) => {
        if (n !== seq.current) return;
        setPlan(p);
        setPlanFor(dest);
        setPlanError('');
        if (pathDriven) clearError();
        setPlanning(false);
      },
      (e) => {
        if (n !== seq.current) return;
        setPlan(null);
        setPlanFor(dest);
        setPlanError(errText(e));
        setPlanning(false);
      },
    );
  };

  // Editing the folder re-plans after a pause; an empty field drops the plan.
  useEffect(() => {
    if (path.trim() === '') {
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
  }, [path]);

  const choose = async () => {
    try {
      const dir = await api.chooseDirectory(t('move.chooseTitle'));
      if (!dir) return;
      setPath(dir);
      // A picked folder plans at once rather than after the typing pause.
      setPlanFor(dir);
      doReplan(dir, true);
    } catch (e) {
      setPlanError(errText(e));
    }
  };

  const blockers = plan?.blockers ?? [];
  // A blocker names its session the way the list above does.
  const blockerText = (b: api.uiapi.BlockerDTO) => {
    if (!b.sessionId) return b.reason;
    const a = (plan?.affected ?? []).find((x) => x.id === b.sessionId);
    return `${a ? sessionLabel(a) : b.sessionId.slice(0, 8)}: ${b.reason}`;
  };
  const ok = plan !== null && !planning && planFor === path && blockers.length === 0;

  const confirm = async () => {
    if (!plan || !ok || busy) return;
    const res = await run({ planId: plan.id, consented: [] });
    if (res) {
      onDone(res);
      return;
    }
    // The plan is consumed whatever the outcome: refresh the table and re-plan.
    onRefresh();
    doReplan(path, false);
  };

  const rows: MoveSessionItem[] = plan
    ? (plan.affected ?? []).map((a) => ({ key: a.key, label: sessionLabel(a), root: a.root }))
    : sessions;

  return (
    <Dialog
      title={t('moveSession.title')}
      onCancel={onCancel}
      busy={busy}
      buttons={
        <>
          <button className="b" onClick={onCancel} disabled={busy}>
            {t('dlg.cancel')}
          </button>
          <button className="b pri" disabled={!ok || busy} onClick={confirm}>
            {t('moveSession.confirm')}
          </button>
        </>
      }
    >
      <div className="sub">{t('moveSession.hint')}</div>
      <div className="list">
        <div className="row head move">
          <span />
          <span>{t('dlg.session')}</span>
          <span>{t('move.from')}</span>
          <span />
        </div>
        {rows.map((r) => (
          <div key={r.key} className="row">
            <span />
            <span>{r.label}</span>
            <span className="mono">{shortPath(r.root, home)}</span>
            <span />
          </div>
        ))}
      </div>
      <div className="sub" style={{ marginTop: 6 }}>
        {t('moveSession.to')}
      </div>
      <div className="pathrow">
        <input className="p" aria-label={t('moveSession.to')} value={path} onChange={(e) => setPath(e.target.value)} />
        <button className="b" onClick={choose} disabled={busy}>
          {t('move.choose')}
        </button>
      </div>
      {blockers.length > 0 && (
        <div className="warn" role="alert">
          {blockers.map((b, i) => (
            <div key={i}>{blockerText(b)}</div>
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
