import { useCallback, useEffect, useRef, useState } from 'react';
import * as api from '../api';
import { useT } from '../i18n';
import Dialog, { errText } from '../dialogs/Dialog';
import './profiles.css';

interface Props {
  /** Called after any change so the session list and switcher reload. */
  onProfilesChanged: () => void;
  /** Scroll the section into view when it mounts (Settings opened from the switcher). */
  focus?: boolean;
}

export default function ProfilesSection({ onProfilesChanged, focus }: Props) {
  const t = useT();
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (focus) ref.current?.scrollIntoView?.({ block: 'start' });
  }, []); // eslint-disable-line react-hooks/exhaustive-deps
  const [list, setList] = useState<api.uiapi.ProfileDTO[]>([]);
  const [error, setError] = useState('');
  const [name, setName] = useState('');
  const [dir, setDir] = useState('');
  const [renaming, setRenaming] = useState<{ from: string; to: string } | null>(null);
  const [removing, setRemoving] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(
    () =>
      Promise.resolve(api.Profiles()).then(
        (d) => setList(d?.profiles ?? []),
        (e) => setError(errText(e)),
      ),
    [],
  );
  useEffect(() => {
    load();
  }, [load]);

  /** Runs a change; on success reloads and notifies, on failure shows the backend message. */
  const run = async (fn: () => Promise<void>): Promise<boolean> => {
    setBusy(true);
    try {
      await fn();
      setError('');
      await load();
      onProfilesChanged();
      return true;
    } catch (e) {
      setError(errText(e));
      return false;
    } finally {
      setBusy(false);
    }
  };

  const pick = async () => {
    try {
      const d = await api.chooseDirectory(t('profiles.folder'));
      if (d) setDir(d);
    } catch (e) {
      setError(errText(e));
    }
  };

  const add = async () => {
    if (await run(() => api.AddProfile(name.trim(), dir))) {
      setName('');
      setDir('');
    }
  };

  const saveRename = async () => {
    if (!renaming) return;
    const { from, to } = renaming;
    if (to.trim() === from) return setRenaming(null);
    if (await run(() => api.RenameProfile(from, to.trim()))) setRenaming(null);
  };

  const doRemove = async () => {
    if (removing === null) return;
    const n = removing;
    setRemoving(null);
    await run(() => api.RemoveProfile(n));
  };

  return (
    <div className="field profiles-section" id="profiles-section" ref={ref}>
      <div className="lbl">{t('profiles.title')}</div>
      {list.map((p) => (
        <div className="prof-row" key={p.name}>
          <div className="prof-info">
            {renaming?.from === p.name ? (
              <input
                type="text"
                autoFocus
                aria-label={t('profiles.rename')}
                value={renaming.to}
                onChange={(e) => setRenaming({ from: p.name, to: e.target.value })}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') {
                    e.preventDefault();
                    saveRename();
                  } else if (e.key === 'Escape') {
                    e.preventDefault();
                    e.stopPropagation();
                    setRenaming(null);
                  }
                }}
              />
            ) : (
              <span className="prof-name">{p.name}</span>
            )}
            <span className="sub mono prof-folder">{p.claudeDir}</span>
          </div>
          <button className="b" disabled={busy} onClick={() => setRenaming({ from: p.name, to: p.name })}>
            {t('profiles.rename')}
          </button>
          <button className="b" disabled={busy} onClick={() => setRemoving(p.name)}>
            {t('profiles.remove')}
          </button>
        </div>
      ))}
      <div className="inline prof-add">
        <input type="text" aria-label={t('profiles.name')} placeholder={t('profiles.name')} value={name} onChange={(e) => setName(e.target.value)} />
        <button className="b" onClick={pick}>
          {t('profiles.choose')}
        </button>
        <span className="mono prof-folder">{dir}</span>
        <button className="b pri" disabled={busy || name.trim() === '' || dir === ''} onClick={add}>
          {t('profiles.addButton')}
        </button>
      </div>
      {error && (
        <div className="err" role="alert">
          {error}
        </div>
      )}
      {removing !== null && (
        <Dialog
          title={t('profiles.remove')}
          onCancel={() => setRemoving(null)}
          buttons={
            <>
              <button className="b" onClick={() => setRemoving(null)}>
                {t('dlg.cancel')}
              </button>
              <button className="b red" onClick={doRemove}>
                {t('profiles.remove')}
              </button>
            </>
          }
        >
          <div>{t('profiles.removeConfirm', { name: removing })}</div>
        </Dialog>
      )}
    </div>
  );
}
