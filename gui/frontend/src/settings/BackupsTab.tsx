import { useCallback, useEffect, useState } from 'react';
import * as api from '../api';
import { tp, useT } from '../i18n';
import { formatDate, formatSize } from '../table/model';
import Dialog, { errText, type Applied } from '../dialogs/Dialog';
import RestoreDialog from '../dialogs/RestoreDialog';

interface Props {
  home: string;
  /** The Claude folder the session list currently shows; backups from another folder cannot be restored here. */
  configDir?: string;
  onRefresh: () => void;
  onDone: (r: Applied) => void;
}

export default function BackupsTab({ home, configDir, onRefresh, onDone }: Props) {
  const t = useT();
  const [list, setList] = useState<api.uiapi.BackupDTO[] | null>(null);
  const [error, setError] = useState('');
  const [status, setStatus] = useState('');
  const [plan, setPlan] = useState<{ id: string; plan: api.uiapi.PlanDTO | null; error: string } | null>(null);
  const [ticked, setTicked] = useState<Set<string>>(new Set());
  const [confirm, setConfirm] = useState<string[] | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [profiles, setProfiles] = useState<api.uiapi.ProfileDTO[]>([]);

  const load = useCallback(
    () =>
      api.Backups().then(
        (b) => {
          setList(b ?? []);
          setError('');
        },
        (e) => setError(errText(e)),
      ),
    [],
  );
  useEffect(() => {
    load();
    Promise.resolve(api.Profiles()).then(
      (d) => setProfiles(d?.profiles ?? []),
      () => {},
    );
  }, [load]);

  const norm = (p: string) => p.replace(/[\\/]+$/, '');
  const isForeign = (b: api.uiapi.BackupDTO) => !!b.configDir && !!configDir && norm(b.configDir) !== norm(configDir);
  const folderLabel = (dir: string) => {
    const p = profiles.find((x) => norm(x.claudeDir) === norm(dir));
    return p ? t('profiles.otherProfile', { name: p.name }) : dir;
  };

  const opLabel = (op: string) => (['delete', 'delete-data', 'move', 'rename'].includes(op) ? t(`backups.op.${op}`) : op);

  const restore = (id: string) =>
    api.PlanRestore(id).then(
      (p) => setPlan({ id, plan: p, error: '' }),
      (e) => setPlan({ id, plan: null, error: errText(e) }),
    );

  const toggle = (id: string) =>
    setTicked((s) => {
      const n = new Set(s);
      if (!n.delete(id)) n.add(id);
      return n;
    });

  const sizeOf = (ids: string[]) => (list ?? []).filter((b) => ids.includes(b.id)).reduce((n, b) => n + (b.size ?? 0), 0);

  const doDelete = async () => {
    if (!confirm || deleting) return;
    const ids = confirm;
    setDeleting(true);
    setStatus('');
    setError('');
    try {
      const res = await api.DeleteBackups(ids);
      const deleted = res.deleted ?? [];
      if (deleted.length > 0) setStatus(tp('backups.deleted', deleted.length));
      if (res.error) setError(res.error);
      setTicked((s) => new Set([...s].filter((id) => !deleted.includes(id))));
      setConfirm(null);
      await load();
      if (res.error) setError(res.error);
    } catch (e) {
      setConfirm(null);
      setError(errText(e));
    } finally {
      setDeleting(false);
    }
  };

  const allIds = (list ?? []).map((b) => b.id);
  const tickedIds = allIds.filter((id) => ticked.has(id));

  return (
    <div>
      {error && <div className="err" role="alert">{error}</div>}
      {status && <div className="sub" role="status">{status}</div>}
      {list && list.length === 0 && <div className="sub">{t('backups.empty')}</div>}
      {list && list.length > 0 && (
        <>
          <div className="inline bulk">
            <button className="b" disabled={deleting || tickedIds.length === 0} onClick={() => setConfirm(tickedIds)}>
              {t('backups.deleteSelected')}
            </button>
            <button className="b" disabled={deleting} onClick={() => setConfirm(allIds)}>
              {t('backups.deleteAll')}
            </button>
          </div>
          <table className="backups">
            <thead>
              <tr>
                <th />
                <th>{t('backups.id')}</th>
                <th>{t('backups.op')}</th>
                <th>{t('backups.date')}</th>
                <th>{t('backups.sessions')}</th>
                <th>{t('backups.size')}</th>
                <th>{t('backups.status')}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {list.map((b) => (
                <tr key={b.id} className={b.restored ? 'restored' : undefined}>
                  <td>
                    <input
                      type="checkbox"
                      aria-label={t('backups.select', { id: b.id })}
                      checked={ticked.has(b.id)}
                      disabled={deleting}
                      onChange={() => toggle(b.id)}
                    />
                  </td>
                  <td className="mono">{b.id}</td>
                  <td>{opLabel(b.op)}</td>
                  <td>{formatDate(b.created)}</td>
                  <td>{b.sessions}</td>
                  <td>{formatSize(b.size ?? 0)}</td>
                  <td>
                    {b.restored ? t('backups.restored') : t('backups.available')}
                    {isForeign(b) && <div className="sub">{folderLabel(b.configDir)}</div>}
                  </td>
                  <td>
                    <button
                      className="b"
                      disabled={b.restored || isForeign(b)}
                      title={isForeign(b) ? t('profiles.switchToRestore') : undefined}
                      onClick={() => restore(b.id)}
                    >
                      {t('backups.restore')}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </>
      )}
      {confirm && (
        <Dialog
          title={t('backups.confirmTitle')}
          onCancel={() => setConfirm(null)}
          busy={deleting}
          buttons={
            <>
              <button className="b" disabled={deleting} onClick={() => setConfirm(null)}>
                {t('dlg.cancel')}
              </button>
              <button className="b red" disabled={deleting} onClick={doDelete}>
                {t('backups.moveToTrash')}
              </button>
            </>
          }
        >
          <div>{tp('backups.confirm', confirm.length, { size: formatSize(sizeOf(confirm)) })}</div>
        </Dialog>
      )}
      {plan && (
        <RestoreDialog
          backupId={plan.id}
          plan={plan.plan}
          planError={plan.error}
          home={home}
          onCancel={() => setPlan(null)}
          onRefresh={() => {
            onRefresh();
            load();
          }}
          onDone={(r) => {
            setPlan(null);
            load();
            onDone(r);
          }}
        />
      )}
    </div>
  );
}
