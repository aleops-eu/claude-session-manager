import { useCallback, useEffect, useState } from 'react';
import { GetToolConfig, List, uiapi } from './api';
import { setLanguage, useT } from './i18n';
import SessionTable, { type TableAction } from './table/SessionTable';
import DeleteDialog from './dialogs/DeleteDialog';
import type { Applied } from './dialogs/Dialog';
import { DeleteDataDialog, MoveDialog, MoveIntoDialog } from './dialogs/MoveDialogs';
import RenameDialog from './dialogs/RenameDialog';
import ResultToast from './dialogs/ResultToast';

function errText(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}

export default function App() {
  const t = useT();
  const [result, setResult] = useState<uiapi.ListResult | null>(null);
  const [error, setError] = useState('');
  const [toast, setToast] = useState('');
  const [done, setDone] = useState<Applied | null>(null);
  // Details and settings (Task 9) plug in here.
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
    load();
    window.addEventListener('focus', load);
    return () => window.removeEventListener('focus', load);
  }, [load]);

  return (
    <>
      {error && (
        <div className="banner" role="alert">
          <span>{t('app.loadError', { message: error })}</span>
          <button className="btn" onClick={load}>
            {t('app.retry')}
          </button>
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
    const row = (id: string) => result?.rows?.find((r) => r.id === id);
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
      default:
        return null;
    }
  }
}
