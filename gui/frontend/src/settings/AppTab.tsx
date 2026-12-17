import { useEffect, useRef, useState } from 'react';
import * as api from '../api';
import { setLanguage, tp, useT } from '../i18n';
import { formatSize } from '../table/model';
import { errText } from '../dialogs/Dialog';
import { UpdateButtons } from '../update/UpdateBanner';
import ProfilesSection from '../profiles/ProfilesSection';

interface Props {
  /** Called after the profiles changed so the session list is reloaded. */
  onProfilesChanged: () => void;
  /** Scroll to the profiles section once it is shown. */
  focusProfiles?: boolean;
}

type Config = api.toolconfig.Config;

const DEFAULT_BACKUP_DAYS = 30;
// Whole numbers only; negatives still go to the backend, which reports the error.
const VALID_DAYS = /^-?\d+$/;

export default function AppTab({ onProfilesChanged, focusProfiles }: Props) {
  const t = useT();
  const [cfg, setCfg] = useState<Config | null>(null);
  const [error, setError] = useState('');
  const [terminal, setTerminal] = useState('');
  const [custom, setCustom] = useState(false);
  const [days, setDays] = useState('30');
  const [version, setVersion] = useState('');
  const [checking, setChecking] = useState(false);
  const [checked, setChecked] = useState<api.main.UpdateInfo | null>(null);
  const [stats, setStats] = useState<{ count: number; size: number } | null>(null);

  // The days value last sent (or saved), so Enter followed by blur saves once.
  const sentDays = useRef<string | null>(null);

  // The latest config, updated before each SetToolConfig await so a save that
  // starts while another is in flight is built on top of it, not a stale copy.
  const latest = useRef<Config | null>(null);

  // Saved on unmount too, so closing the dialog does not lose an edited command or day count.
  const pending = useRef<{ cfg: Config; terminal: string; custom: boolean; days: string } | null>(null);
  useEffect(() => {
    pending.current = cfg ? { cfg, terminal, custom, days } : null;
  }, [cfg, terminal, custom, days]);
  useEffect(
    () => () => {
      const p = pending.current;
      if (!p) return;
      const next = { ...(latest.current ?? p.cfg) } as Config;
      let changed = false;
      if (p.custom && p.terminal !== p.cfg.terminal) {
        next.terminal = p.terminal;
        changed = true;
      }
      const d = p.days.trim();
      if (VALID_DAYS.test(d) && d !== sentDays.current && d !== String(p.cfg.backupDays ?? DEFAULT_BACKUP_DAYS)) {
        next.backupDays = Number(d);
        changed = true;
      }
      if (changed) api.SetToolConfig(next).catch(() => {});
    },
    [],
  );

  useEffect(() => {
    api.GetToolConfig().then(
      (c) => {
        latest.current = c;
        setCfg(c);
        setTerminal(c.terminal);
        setCustom(c.terminal !== '');
        setDays(String(c.backupDays ?? DEFAULT_BACKUP_DAYS));
        sentDays.current = null;
      },
      (e) => setError(errText(e)),
    );
    Promise.resolve(api.Version()).then((v) => setVersion(v ?? ''), () => {});
    Promise.resolve(api.Backups()).then(
      (b) => setStats({ count: (b ?? []).length, size: (b ?? []).reduce((n, x) => n + (x.size ?? 0), 0) }),
      () => {},
    );
  }, []);

  if (!cfg) return error ? <div className="err" role="alert">{error}</div> : <div className="sub">{t('app.loading')}</div>;

  const save = async (patch: Partial<Config>): Promise<boolean> => {
    const prev = latest.current ?? cfg;
    const next = { ...prev, ...patch } as Config;
    latest.current = next;
    try {
      await api.SetToolConfig(next);
      setCfg(latest.current);
      setError('');
      return true;
    } catch (e) {
      // Roll back only our own change, keeping any save that started after it.
      if (latest.current === next) latest.current = prev;
      else if (latest.current) latest.current = { ...latest.current, ...Object.fromEntries(Object.keys(patch).map((k) => [k, (prev as any)[k]])) } as Config;
      setError(errText(e));
      return false;
    }
  };

  const saveDays = async () => {
    const saved = String(cfg.backupDays ?? DEFAULT_BACKUP_DAYS);
    const d = days.trim();
    if (!VALID_DAYS.test(d) || d === saved) {
      setDays(saved);
      return;
    }
    if (d === sentDays.current) return;
    sentDays.current = d;
    // Range validation (negative values) is done by the backend; its message is shown.
    if (!(await save({ backupDays: Number(d) }))) {
      sentDays.current = null;
      setDays(saved);
    }
  };

  const onLanguage = async (lang: string) => {
    if (await save({ language: lang })) setLanguage(lang === 'ru' || lang === 'en' ? lang : '');
  };
  const checkNow = async () => {
    setChecking(true);
    try {
      setChecked(await api.Check(true));
    } catch (e) {
      setChecked({ available: false, error: errText(e) } as api.main.UpdateInfo);
    }
    setChecking(false);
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
      <ProfilesSection focus={focusProfiles} onProfilesChanged={onProfilesChanged} />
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
                if (cfg.terminal !== '') save({ terminal: '' });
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
              onBlur={() => terminal !== cfg.terminal && save({ terminal })}
              onKeyDown={(e) => e.key === 'Enter' && terminal !== cfg.terminal && save({ terminal })}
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
            max={36500}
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
      <div className="field">
        <div className="lbl">{t('update.section')}</div>
        {version && <div className="sub">{t('update.current', { version })}</div>}
        <label>
          <input type="checkbox" checked={cfg.autoUpdateCheck !== false} onChange={(e) => save({ autoUpdateCheck: e.target.checked })} />{' '}
          {t('update.auto')}
        </label>
        <div className="inline" style={{ marginTop: 4 }}>
          <button className="btn" disabled={checking} onClick={checkNow}>
            {t('update.checkNow')}
          </button>
          {checked && checked.error && (
            <span className="err" role="alert">
              {checked.error}
            </span>
          )}
          {checked && !checked.error && !checked.available && <span className="sub">{t('update.upToDate')}</span>}
          {checked && !checked.error && checked.available && (
            <>
              <span>{t('update.available', { version: checked.latest })}</span>
              <UpdateButtons info={checked} />
            </>
          )}
        </div>
      </div>
      {error && <div className="err" role="alert">{error}</div>}
    </div>
  );
}
