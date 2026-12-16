import { useEffect, useRef, useState } from 'react';
import * as api from '../api';
import { setLanguage, tp, useT } from '../i18n';
import { formatSize } from '../table/model';
import { errText } from '../dialogs/Dialog';

interface Props {
  /** Called after the Claude folder changed so the session list is reloaded. */
  onClaudeDirChanged: () => void;
}

type Config = api.toolconfig.Config;

const DEFAULT_BACKUP_DAYS = 30;

export default function AppTab({ onClaudeDirChanged }: Props) {
  const t = useT();
  const [cfg, setCfg] = useState<Config | null>(null);
  const [error, setError] = useState('');
  const [terminal, setTerminal] = useState('');
  const [custom, setCustom] = useState(false);
  const [days, setDays] = useState('30');
  const [stats, setStats] = useState<{ count: number; size: number } | null>(null);

  // Saved on unmount too, so closing the dialog does not lose an edited command.
  const pending = useRef<{ cfg: Config; terminal: string } | null>(null);
  useEffect(() => {
    pending.current = cfg && terminal !== cfg.terminal && custom ? { cfg, terminal } : null;
  }, [cfg, terminal, custom]);
  useEffect(
    () => () => {
      const p = pending.current;
      if (p) api.SetToolConfig({ ...p.cfg, terminal: p.terminal } as Config).catch(() => {});
    },
    [],
  );

  useEffect(() => {
    api.GetToolConfig().then(
      (c) => {
        setCfg(c);
        setTerminal(c.terminal);
        setCustom(c.terminal !== '');
        setDays(String(c.backupDays ?? DEFAULT_BACKUP_DAYS));
      },
      (e) => setError(errText(e)),
    );
    Promise.resolve(api.Backups()).then(
      (b) => setStats({ count: (b ?? []).length, size: (b ?? []).reduce((n, x) => n + (x.size ?? 0), 0) }),
      () => {},
    );
  }, []);

  if (!cfg) return error ? <div className="err" role="alert">{error}</div> : <div className="sub">{t('app.loading')}</div>;

  const save = async (next: Config): Promise<boolean> => {
    try {
      await api.SetToolConfig(next);
      setCfg(next);
      setError('');
      return true;
    } catch (e) {
      setError(errText(e));
      return false;
    }
  };

  const saveDays = async () => {
    const saved = String(cfg.backupDays ?? DEFAULT_BACKUP_DAYS);
    if (days.trim() === '' || days === saved) {
      setDays(saved);
      return;
    }
    // Validation (negative values) is done by the backend; its message is shown.
    if (!(await save({ ...cfg, backupDays: Number(days) } as Config))) setDays(saved);
  };

  const onLanguage = async (lang: string) => {
    if (await save({ ...cfg, language: lang } as Config)) setLanguage(lang === 'ru' || lang === 'en' ? lang : '');
  };
  const setDir = async (dir: string) => {
    if (await save({ ...cfg, claudeDir: dir } as Config)) onClaudeDirChanged();
  };
  const pickDir = async () => {
    try {
      const dir = await api.chooseDirectory(t('settings.claudeDir'));
      if (dir) await setDir(dir);
    } catch (e) {
      setError(errText(e));
    }
  };

  return (
    <div>
      <div className="field">
        <label className="lbl" htmlFor="f-lang">
          {t('settings.language')}
        </label>
        <select id="f-lang" value={cfg.language} onChange={(e) => onLanguage(e.target.value)}>
          <option value="">{t('settings.language.system')}</option>
          <option value="en">English</option>
          <option value="ru">Русский</option>
        </select>
      </div>
      <div className="field">
        <div className="lbl">{t('settings.claudeDir')}</div>
        <div className="inline">
          <span className="mono">{cfg.claudeDir || t('settings.auto')}</span>
          <button className="b" onClick={pickDir}>
            {t('move.choose')}
          </button>
          {cfg.claudeDir !== '' && (
            <button className="b" onClick={() => setDir('')}>
              {t('settings.auto')}
            </button>
          )}
        </div>
        <div className="sub">{t('settings.claudeDir.hint')}</div>
      </div>
      <div className="field">
        <div className="lbl">{t('settings.terminal')}</div>
        <div className="inline">
          <label>
            <input
              type="radio"
              name="term"
              checked={!custom}
              onChange={() => {
                setCustom(false);
                setTerminal('');
                if (cfg.terminal !== '') save({ ...cfg, terminal: '' } as Config);
              }}
            />{' '}
            {t('settings.terminal.default')}
          </label>
          <label>
            <input type="radio" name="term" checked={custom} onChange={() => setCustom(true)} /> {t('settings.terminal.custom')}
          </label>
        </div>
        {custom && (
          <div className="inline" style={{ marginTop: 4 }}>
            <input
              type="text"
              className="wide"
              aria-label={t('settings.terminal.custom')}
              value={terminal}
              onChange={(e) => setTerminal(e.target.value)}
              onBlur={() => terminal !== cfg.terminal && save({ ...cfg, terminal } as Config)}
              onKeyDown={(e) => e.key === 'Enter' && terminal !== cfg.terminal && save({ ...cfg, terminal } as Config)}
            />
          </div>
        )}
        <div className="sub">{t('settings.terminal.hint')}</div>
      </div>
      <div className="field">
        <label className="lbl" htmlFor="f-backup-days">
          {t('settings.backupDays')}
        </label>
        <div className="inline">
          <input
            id="f-backup-days"
            type="number"
            min={0}
            step={1}
            value={days}
            onChange={(e) => setDays(e.target.value)}
            onBlur={saveDays}
            onKeyDown={(e) => e.key === 'Enter' && saveDays()}
          />
        </div>
        <div className="sub">{t('settings.backupDays.hint')}</div>
        {stats && <div className="sub">{tp('settings.backupDays.summary', stats.count, { size: formatSize(stats.size) })}</div>}
      </div>
      {error && <div className="err" role="alert">{error}</div>}
    </div>
  );
}
