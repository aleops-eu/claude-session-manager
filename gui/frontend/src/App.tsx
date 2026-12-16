import { useCallback, useEffect, useState } from 'react';
import { GetToolConfig, List, uiapi } from './api';
import { setLanguage, useT } from './i18n';
import SessionTable, { type TableAction } from './table/SessionTable';

function errText(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}

export default function App() {
  const t = useT();
  const [result, setResult] = useState<uiapi.ListResult | null>(null);
  const [error, setError] = useState('');
  const [toast, setToast] = useState('');
  // Dialogs (Task 8) and details/settings (Task 9) plug in here.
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
      {openDialog && (
        <div className="toast" role="dialog">
          <span>{t('app.dialogPlaceholder')}</span>
          <button className="link" onClick={() => setOpenDialog(null)}>
            {t('app.dismiss')}
          </button>
        </div>
      )}
    </>
  );
}
