import { useCallback, useEffect, useState } from 'react';
import * as api from './api';
import { Check, GetToolConfig, List, uiapi } from './api';
import { setLanguage, useT } from './i18n';
import SessionTable, { type TableAction } from './table/SessionTable';
import DeleteDialog from './dialogs/DeleteDialog';
import type { Applied } from './dialogs/Dialog';
import { DeleteDataDialog, MoveDialog, MoveIntoDialog } from './dialogs/MoveDialogs';
import MoveSessionDialog from './dialogs/MoveSessionDialog';
import RenameDialog from './dialogs/RenameDialog';
import ResultToast from './dialogs/ResultToast';
import DetailsDialog from './details/DetailsDialog';
import UpdateBanner from './update/UpdateBanner';
import SettingsDialog from './settings/SettingsDialog';

function errText(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}

export default function App() {
  const t = useT();
  const [result, setResult] = useState<uiapi.ListResult | null>(null);
  const [error, setError] = useState('');
  const [toast, setToast] = useState('');
  const [done, setDone] = useState<Applied | null>(null);
  const [update, setUpdate] = useState<api.main.UpdateInfo | null>(null);
  // Bumped by a manual check so a banner dismissed with "Later" shows again.
  const [updateSeq, setUpdateSeq] = useState(0);
  const [openDialog, setOpenDialog] = useState<TableAction | null>(null);

  const load = useCallback(() => {
    List()
      .then((r) => {
        if (r.error) setError(r.error);
        else {
          setError('');
          setResult(r);
        }
      })
      .catch((e) => setError(errText(e)));
  }, []);

  useEffect(() => {
    GetToolConfig()
      .then((cfg) => setLanguage(cfg.language === 'ru' || cfg.language === 'en' ? cfg.language : ''))
      .catch(() => {});
    Promise.resolve(Check(false)).then((i) => setUpdate(i ?? null), () => {});
    load();
    window.addEventListener('focus', load);
    return () => window.removeEventListener('focus', load);
  }, [load]);

  // The macOS menu: csm → Settings… and csm → Check for Updates….
  useEffect(() => {
    const openSettings = () => setOpenDialog((cur) => (cur?.kind === 'settings' ? cur : { kind: 'settings' }));
    const checkUpdates = () => {
      Promise.resolve(Check(true)).then(
        (i) => {
          if (!i) return;
          if (i.error) setToast(t('update.failed', { message: i.error }));
          else if (i.available) {
            setUpdate({ ...i, skipped: false } as api.main.UpdateInfo);
            setUpdateSeq((n) => n + 1);
          } else setToast(t('update.latestVersion', { version: i.current }));
        },
        (e) => setToast(t('update.failed', { message: errText(e) })),
      );
    };
    const offs = [api.onMenu('menu:settings', openSettings), api.onMenu('menu:check-updates', checkUpdates)];
    return () => offs.forEach((off) => off?.());
  }, [t]);

  // Cmd+, on macOS (Ctrl+, elsewhere) opens Settings, as in other desktop apps.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== ',' || !(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey) return;
      e.preventDefault();
      setOpenDialog((cur) => (cur?.kind === 'settings' ? cur : { kind: 'settings' }));
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  return (
    <>
      <UpdateBanner key={updateSeq} info={update} />
      {error && (
        <div className="banner" role="alert">
          <span>{t('app.loadError', { message: error })}</span>
          <button className="btn" onClick={load}>
            {t('app.retry')}
          </button>
        </div>
      )}
      {result?.toolConfigError && (
        <div className="banner" role="alert">
          <span>{t('app.toolConfigError', { message: result.toolConfigError })}</span>
        </div>
      )}
      {toast && (
        <div className="toast" role="alert">
          <span>{toast}</span>
          <button className="link" onClick={() => setToast('')}>
            {t('app.dismiss')}
          </button>
        </div>
      )}
      {result ? (
        <SessionTable result={result} onRefresh={load} onAction={setOpenDialog} onError={setToast} />
      ) : (
        !error && <p style={{ padding: 16 }}>{t('app.loading')}</p>
      )}
      {done && <ResultToast result={done} onDismiss={() => setDone(null)} />}
      {openDialog && result && renderDialog(openDialog)}
    </>
  );

  function renderDialog(a: TableAction) {
    const close = () => setOpenDialog(null);
    const common = {
      home: result?.home ?? '',
      onCancel: close,
      onRefresh: load,
      onDone: (r: Applied) => {
        close();
        setDone(r);
        load();
      },
    };
    const row = (id: string) => result?.rows?.find((r) => r.key === id);
    switch (a.kind) {
      case 'rename': {
        const r = row(a.ids[0]);
        return (
          <RenameDialog id={a.ids[0]} currentName={r ? r.name || r.firstPrompt : ''} onCancel={close} onRefresh={load} onDone={common.onDone} />
        );
      }
      case 'delete':
        return <DeleteDialog ids={a.ids} onCancel={close} onRefresh={load} onDone={common.onDone} />;
      case 'deleteData':
        return <DeleteDataDialog ids={a.ids} {...common} />;
      case 'move':
        if (a.bulk) return <MoveIntoDialog ids={a.ids} {...common} />;
        return <MoveDialog id={a.ids[0]} currentRoot={row(a.ids[0])?.root ?? ''} {...common} />;
      case 'moveSession': {
        const sessions = a.ids.map((k) => {
          const r = row(k);
          return { key: k, label: r ? r.name || r.firstPrompt || r.short : k, root: r?.root ?? '' };
        });
        return <MoveSessionDialog ids={a.ids} sessions={sessions} {...common} />;
      }
      case 'details':
        return <DetailsDialog id={a.id} home={result?.home ?? ''} onClose={close} onError={setToast} />;
      case 'settings':
        return (
          <SettingsDialog
            home={result?.home ?? ''}
            initialSection={a.section}
            onClose={close}
            onRefresh={load}
            onDone={(r) => {
              setDone(r);
              load();
            }}
          />
        );
      default:
        return null;
    }
  }
}
