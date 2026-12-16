import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import * as api from '../api';
import { useT } from '../i18n';
import './dialogs.css';

export function errText(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}

interface Props {
  title: string;
  children: ReactNode;
  buttons: ReactNode;
  onCancel: () => void;
  /** While busy, Escape does not cancel. */
  busy?: boolean;
  className?: string;
}

// Open dialogs, oldest first: only the topmost one reacts to Escape.
const stack: symbol[] = [];

/** Modal shell: backdrop, title, body and a button bar. Escape cancels. */
export default function Dialog({ title, children, buttons, onCancel, busy = false, className = '' }: Props) {
  const me = useRef(Symbol('dialog'));
  useEffect(() => {
    const id = me.current;
    stack.push(id);
    return () => {
      const i = stack.indexOf(id);
      if (i >= 0) stack.splice(i, 1);
    };
  }, []);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || stack[stack.length - 1] !== me.current) return;
      if (!busy) onCancel();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onCancel, busy]);
  return (
    <div className="dlg-backdrop">
      <div className={`dlg ${className}`.trim()} role="dialog" aria-modal="true" aria-label={title}>
        <h4>{title}</h4>
        <div className="body">{children}</div>
        <div className="btns">{buttons}</div>
      </div>
    </div>
  );
}

/** The Go-side message for a plan that is gone (used once or timed out). */
const PLAN_EXPIRED = 'plan expired, please retry';

export interface Applied {
  backupId: string;
  warnings: string[];
}

/**
 * Runs Apply with a re-entrancy guard. Resolves to the result on success and
 * to null when Apply failed or was blocked (the message is in `error`). The
 * plan is single-use on the Go side, so the caller must re-plan after a null.
 */
export function useApply() {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const running = useRef(false);

  const run = useCallback(
    async (req: Partial<api.uiapi.ApplyRequest> & { planId: string }): Promise<Applied | null> => {
      if (running.current) return null;
      running.current = true;
      setBusy(true);
      setError('');
      try {
        const res = await api.Apply({ includeMemory: false, name: '', consented: [], ...req } as api.uiapi.ApplyRequest);
        if (res.error || res.blocked) {
          setError(res.error === PLAN_EXPIRED ? t('dlg.planExpired') : res.error || t('dlg.blocked'));
          return null;
        }
        return { backupId: res.backupId ?? '', warnings: res.warnings ?? [] };
      } catch (e) {
        setError(errText(e));
        return null;
      } finally {
        running.current = false;
        setBusy(false);
      }
    },
    [t],
  );
  return { busy, error, run, clearError: () => setError('') };
}
