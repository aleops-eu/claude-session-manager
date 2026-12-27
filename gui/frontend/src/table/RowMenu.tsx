import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import type { Platform, Row } from './model';
import { useT } from '../i18n';

export type RowAction = 'open' | 'openRemote' | 'remoteLink' | 'rename' | 'move' | 'moveSession' | 'reveal' | 'delete' | 'deleteData';

interface Item {
  action: RowAction;
  label: string;
  danger?: boolean;
  disabled: boolean;
  hint?: string;
}

export function menuItems(row: Row, platform: Platform, t: ReturnType<typeof useT>): Item[] {
  const unrec = row.recognized ? undefined : t('menu.unrecognized');
  const noRoot = row.rootMissing ? t('menu.rootMissing') : !row.root ? t('menu.rootUnknown') : undefined;
  const reveal =
    platform === 'mac' ? t('menu.revealMac') : platform === 'windows' ? t('menu.revealWin') : t('menu.revealOther');
  const items: Item[] = [
    { action: 'open', label: t('menu.open'), disabled: !!(unrec || noRoot), hint: unrec ?? noRoot },
    { action: 'openRemote', label: t('menu.openRemote'), disabled: !!(unrec || noRoot || row.running), hint: unrec ?? noRoot ?? (row.running ? t('menu.runningRemote') : undefined) },
    { action: 'rename', label: t('menu.rename'), disabled: !!unrec, hint: unrec },
    { action: 'move', label: t('menu.move'), disabled: !!unrec, hint: unrec },
    { action: 'moveSession', label: t('menu.moveSession'), disabled: !!unrec, hint: unrec },
    { action: 'reveal', label: reveal, disabled: !!noRoot, hint: noRoot },
    { action: 'delete', label: t('menu.delete'), danger: true, disabled: !!unrec, hint: unrec },
    { action: 'deleteData', label: t('menu.deleteData'), danger: true, disabled: !!unrec, hint: unrec },
  ];
  if (row.remoteControl) items.splice(2, 0, { action: 'remoteLink', label: t('menu.remoteLink'), disabled: false });
  return items;
}

interface Props {
  row: Row;
  platform: Platform;
  onAction: (action: RowAction, row: Row) => void;
}

export default function RowMenu({ row, platform, onAction }: Props) {
  const t = useT();
  const [pos, setPos] = useState<{ x: number; y: number } | null>(null);
  const btn = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!pos) return;
    const close = () => setPos(null);
    const onDown = (e: MouseEvent) => {
      if (!menu.current?.contains(e.target as Node) && !btn.current?.contains(e.target as Node)) close();
    };
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && close();
    document.addEventListener('mousedown', onDown);
    document.addEventListener('keydown', onKey);
    window.addEventListener('blur', close);
    return () => {
      document.removeEventListener('mousedown', onDown);
      document.removeEventListener('keydown', onKey);
      window.removeEventListener('blur', close);
    };
  }, [pos]);

  // Keep the popup inside the window: flip above the button when it would overflow.
  useLayoutEffect(() => {
    if (!pos || !menu.current || !btn.current) return;
    const m = menu.current.getBoundingClientRect();
    const b = btn.current.getBoundingClientRect();
    const y = b.bottom + m.height > window.innerHeight ? Math.max(0, b.top - m.height) : b.bottom;
    const x = Math.max(0, Math.min(b.right - m.width, window.innerWidth - m.width));
    if (x !== pos.x || y !== pos.y) setPos({ x, y });
  }, [pos]);

  return (
    <>
      <button
        ref={btn}
        className="dots"
        aria-label={t('menu.actions')}
        aria-haspopup="menu"
        onClick={(e) => {
          e.stopPropagation();
          const r = e.currentTarget.getBoundingClientRect();
          setPos(pos ? null : { x: r.right, y: r.bottom });
        }}
        onDoubleClick={(e) => e.stopPropagation()}
      >
        ⋯
      </button>
      {pos && (
        <div ref={menu} className="menu" role="menu" style={{ left: pos.x, top: pos.y }}>
          {menuItems(row, platform, t).map((it) => (
            <button
              key={it.action}
              role="menuitem"
              className={it.danger ? 'danger' : undefined}
              disabled={it.disabled}
              title={it.hint}
              onClick={(e) => {
                e.stopPropagation();
                setPos(null);
                onAction(it.action, row);
              }}
            >
              {it.label}
            </button>
          ))}
        </div>
      )}
    </>
  );
}
