import { useCallback, useEffect, useRef, useState } from 'react';
import * as api from '../api';
import { useT } from '../i18n';
import { errText } from '../dialogs/Dialog';
import './profiles.css';

interface Props {
  /** Changes whenever the session list is reloaded, so the profile list is refetched too. */
  reloadKey?: unknown;
  onSwitched: () => void;
  /** Opens Settings at the profiles section (used by both "Add" and "Manage"). */
  onManage: () => void;
  onError: (message: string) => void;
}

interface Entry {
  name: string;
  dir: string;
  label: string;
}

/** Always-visible profile button with a keyboard-accessible menu. */
export default function ProfileSwitcher({ reloadKey, onSwitched, onManage, onError }: Props) {
  const t = useT();
  const [data, setData] = useState<api.uiapi.ProfilesDTO | null>(null);
  const [open, setOpen] = useState(false);
  const btn = useRef<HTMLButtonElement>(null);
  const items = useRef<(HTMLButtonElement | null)[]>([]);
  const root = useRef<HTMLDivElement>(null);
  // Set while SwitchProfile is pending, so a second choice is ignored.
  const switching = useRef(false);

  useEffect(() => {
    let live = true;
    Promise.resolve(api.Profiles()).then(
      (d) => live && setData(d ?? null),
      (e) => live && onError(errText(e)),
    );
    return () => {
      live = false;
    };
  }, [reloadKey]);

  const stored = data?.profiles ?? [];
  const active = stored.some((p) => p.name === data?.active) ? (data?.active ?? '') : '';
  const entries: Entry[] = [
    { name: '', dir: data?.defaultDir ?? '', label: t('profiles.default') },
    ...stored.map((p) => ({ name: p.name, dir: p.claudeDir, label: p.name })),
  ];
  const count = entries.length + 2; // + Add, Manage
  const activeIdx = Math.max(0, entries.findIndex((e) => e.name === active));

  const close = useCallback((refocus: boolean) => {
    setOpen(false);
    if (refocus) btn.current?.focus();
  }, []);

  // Focus the active item on open.
  useEffect(() => {
    if (open) items.current[activeIdx]?.focus();
  }, [open]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (root.current && !root.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', onDown);
    return () => document.removeEventListener('mousedown', onDown);
  }, [open]);

  const choose = async (name: string) => {
    close(true);
    if (name === active || switching.current) return;
    switching.current = true;
    try {
      await api.SwitchProfile(name);
      onSwitched();
    } catch (e) {
      onError(errText(e));
    } finally {
      switching.current = false;
    }
  };

  const manage = () => {
    close(true);
    onManage();
  };

  const activate = (i: number) => {
    if (i < entries.length) void choose(entries[i].name);
    else manage();
  };

  const onKeyDown = (e: React.KeyboardEvent) => {
    const cur = items.current.findIndex((el) => el === document.activeElement);
    const go = (i: number) => {
      e.preventDefault();
      items.current[(i + count) % count]?.focus();
    };
    switch (e.key) {
      case 'ArrowDown':
        return go(cur + 1);
      case 'ArrowUp':
        return go(cur < 0 ? count - 1 : cur - 1);
      case 'Home':
        return go(0);
      case 'End':
        return go(count - 1);
      case 'Enter':
      case ' ':
        e.preventDefault();
        return activate(cur < 0 ? activeIdx : cur);
      case 'Escape':
        e.preventDefault();
        e.stopPropagation();
        return close(true);
      case 'Tab':
        return close(false);
    }
  };

  const current = entries[activeIdx];
  return (
    <div className="prof" ref={root}>
      <button
        ref={btn}
        className="btn prof-btn"
        aria-haspopup="menu"
        aria-expanded={open}
        title={current.dir || undefined}
        onClick={() => setOpen((o) => !o)}
        onKeyDown={(e) => {
          if (e.key === 'ArrowDown' && !open) {
            e.preventDefault();
            setOpen(true);
          }
        }}
      >
        {current.label} ▾
      </button>
      {open && (
        <div className="prof-menu" role="menu" aria-label={t('profiles.title')} onKeyDown={onKeyDown}>
          {entries.map((en, i) => (
            <button
              key={en.name === '' ? '\u0000default' : en.name}
              ref={(el) => (items.current[i] = el)}
              role="menuitemradio"
              aria-checked={en.name === active}
              className="prof-item"
              tabIndex={-1}
              onClick={() => activate(i)}
            >
              <span className="prof-check">{en.name === active ? '✓' : ''}</span>
              <span className="prof-text">
                <span>{en.label}</span>
                <span className="prof-dir">{en.dir}</span>
              </span>
            </button>
          ))}
          <div className="prof-sep" role="separator" />
          {[t('profiles.add'), t('profiles.manage')].map((label, k) => (
            <button
              key={label}
              ref={(el) => (items.current[entries.length + k] = el)}
              role="menuitem"
              className="prof-item"
              tabIndex={-1}
              onClick={manage}
            >
              <span className="prof-check" />
              <span className="prof-text">
                <span>{label}</span>
              </span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
