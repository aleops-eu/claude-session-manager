import { useEffect, useRef, useState } from 'react';
import * as api from '../api';
import { tp, useT } from '../i18n';
import { errText } from '../dialogs/Dialog';
import { formatSize } from '../table/model';

const DEFAULT_CLEANUP = 30;
const DEFAULT_DESKTOP = 0;

type Scope = 'user' | 'project';

/** Parses a whole number >= min; null when it is not one. */
function parseInt0(text: string, min: number): number | null {
  if (!/^\d+$/.test(text.trim())) return null;
  const n = Number(text.trim());
  return n >= min ? n : null;
}

interface NumberFieldProps {
  label: string;
  hint: string;
  min: number;
  current: number;
  /** Text that differs from the current value is saved with the button. */
  value: string;
  onChange: (v: string) => void;
  onSave: (v: string) => Promise<string>;
  children?: React.ReactNode;
}

function NumberField({ label, hint, min, current, value, onChange, onSave, children }: NumberFieldProps) {
  const t = useT();
  const [serverError, setServerError] = useState('');
  const [saved, setSaved] = useState(false);
  const parsed = parseInt0(value, min);
  const invalid = value.trim() !== '' && parsed === null;
  const dirty = parsed !== null && parsed !== current;

  const save = async () => {
    if (parsed === null) return;
    const err = await onSave(String(parsed));
    setServerError(err);
    setSaved(err === '');
  };
  return (
    <div className="field">
      <label className="lbl" htmlFor={`f-${label}`}>
        {label}
      </label>
      <div className="inline">
        <input
          id={`f-${label}`}
          type="text"
          inputMode="numeric"
          size={6}
          value={value}
          onChange={(e) => {
            onChange(e.target.value);
            setServerError('');
            setSaved(false);
          }}
        />
        <button className="b" disabled={!dirty} onClick={save}>
          {t('settings.save')}
        </button>
        {saved && !dirty && <span className="sub">{t('settings.saved')}</span>}
      </div>
      <div className="sub">{hint}</div>
      {invalid && <div className="err" role="alert">{t('settings.minError', { min })}</div>}
      {serverError && <div className="err" role="alert">{serverError}</div>}
      {children}
    </div>
  );
}

export default function ClaudeTab() {
  const t = useT();
  const [scope, setScope] = useState<Scope>('user');
  const [root, setRoot] = useState(''); // text being typed
  const [loadedRoot, setLoadedRoot] = useState(''); // folder the settings are loaded for
  const loadSeq = useRef(0);
  const [s, setS] = useState<api.uiapi.ClaudeSettings | null>(null);
  const [loadError, setLoadError] = useState('');
  const [cleanup, setCleanup] = useState('');
  const [desktop, setDesktop] = useState('');
  const [ckptError, setCkptError] = useState('');
  const [rcError, setRcError] = useState('');
  const [preview, setPreview] = useState<api.uiapi.CleanupPreviewDTO | null>(null);
  const seq = useRef(0);

  const reload = () => {
    const n = ++loadSeq.current;
    if (scope === 'project' && loadedRoot === '') {
      setS(null);
      return Promise.resolve();
    }
    return api.GetClaudeSettings(scope, scope === 'project' ? loadedRoot : '').then(
      (r) => {
        if (n !== loadSeq.current) return;
        setS(r);
        setLoadError('');
        setCleanup(String(r.cleanupPeriodDays ?? DEFAULT_CLEANUP));
        setDesktop(String(r.desktopSessionCleanupPeriodDays ?? DEFAULT_DESKTOP));
      },
      (e) => {
        if (n !== loadSeq.current) return;
        setS(null);
        setLoadError(errText(e));
      },
    );
  };
  useEffect(() => {
    reload();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [scope, loadedRoot]);

  const currentCleanup = s?.cleanupPeriodDays ?? DEFAULT_CLEANUP;
  const typed = parseInt0(cleanup, 1);

  // A shorter retention than the current one deletes sessions: show how many.
  useEffect(() => {
    const n = ++seq.current;
    if (!s || typed === null || typed >= currentCleanup) {
      setPreview(null);
      return;
    }
    const h = setTimeout(() => {
      api.CleanupPreview(typed).then(
        (p) => n === seq.current && setPreview(p),
        () => n === seq.current && setPreview(null),
      );
    }, 200);
    return () => clearTimeout(h);
  }, [s, typed, currentCleanup]);

  const set = async (key: string, value: string): Promise<string> => {
    try {
      await api.SetClaudeSetting(scope, scope === 'project' ? loadedRoot : '', key, value);
      await reload();
      return '';
    } catch (e) {
      await reload(); // drop the rejected value from the field
      return errText(e);
    }
  };

  const pick = async () => {
    try {
      const dir = await api.chooseDirectory(t('settings.projectFolder'));
      if (dir) {
        setRoot(dir);
        setLoadedRoot(dir);
      }
    } catch (e) {
      setLoadError(errText(e));
    }
  };

  return (
    <div>
      <div className="field inline" role="radiogroup" aria-label={t('settings.scope')}>
        {(['user', 'project'] as Scope[]).map((sc) => (
          <label key={sc}>
            <input type="radio" name="scope" checked={scope === sc} onChange={() => setScope(sc)} /> {t(`settings.scope.${sc}`)}
          </label>
        ))}
      </div>
      {scope === 'project' && (
        <div className="field">
          <label className="lbl" htmlFor="f-root">
            {t('settings.projectFolder')}
          </label>
          <div className="inline">
            <input id="f-root" type="text" className="wide" value={root} onChange={(e) => setRoot(e.target.value)}
              onBlur={() => setLoadedRoot(root.trim())}
              onKeyDown={(e) => e.key === 'Enter' && setLoadedRoot(root.trim())}
            />
            <button className="b" onClick={pick}>
              {t('move.choose')}
            </button>
          </div>
          {loadedRoot === '' && <div className="sub">{t('settings.projectHint')}</div>}
        </div>
      )}
      {loadError && <div className="err" role="alert">{loadError}</div>}
      {s && (
        <>
          <NumberField
            label="cleanupPeriodDays"
            hint={t('settings.cleanup.hint', { default: DEFAULT_CLEANUP })}
            min={1}
            current={currentCleanup}
            value={cleanup}
            onChange={setCleanup}
            onSave={(v) => set('cleanupPeriodDays', v)}
          >
            {preview && typed !== null && typed < currentCleanup && (
              <div className="warn" role="status">
                {tp('settings.cleanup.preview', preview.count, { size: formatSize(preview.bytes) })}
              </div>
            )}
          </NumberField>
          {scope === 'user' && (
            <NumberField
              label="desktopSessionCleanupPeriodDays"
              hint={t('settings.desktop.hint')}
              min={0}
              current={s.desktopSessionCleanupPeriodDays ?? DEFAULT_DESKTOP}
              value={desktop}
              onChange={setDesktop}
              onSave={(v) => set('desktopSessionCleanupPeriodDays', v)}
            />
          )}
          <div className="field">
            <label>
              <input
                type="checkbox"
                checked={s.fileCheckpointingEnabled ?? true}
                onChange={async (e) => setCkptError(await set('fileCheckpointingEnabled', String(e.target.checked)))}
              />{' '}
              fileCheckpointingEnabled
            </label>
            <div className="sub">{t('settings.checkpoint.hint')}</div>
            {ckptError && <div className="err" role="alert">{ckptError}</div>}
          </div>
          {scope === 'user' && (
            <div className="field">
              <label>
                <input
                  type="checkbox"
                  checked={s.remoteControlAtStartup ?? false}
                  onChange={async (e) => setRcError(await set('remoteControlAtStartup', String(e.target.checked)))}
                />{' '}
                remoteControlAtStartup
              </label>
              <div className="sub">{t('settings.remoteControl.hint')}</div>
              {rcError && <div className="err" role="alert">{rcError}</div>}
            </div>
          )}
          <div className="sub mono" title={s.path}>
            {s.path}
          </div>
        </>
      )}
    </div>
  );
}
