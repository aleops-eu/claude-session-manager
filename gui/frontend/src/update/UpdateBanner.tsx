import { useState } from 'react';
import * as api from '../api';
import { useT } from '../i18n';
import { errText } from '../dialogs/Dialog';

type Info = api.main.UpdateInfo;

/** Shared install / notes / skip handlers for the banner and the settings section. */
export function useUpdateActions(info: Info) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [cancelled, setCancelled] = useState(false);

  const openPage = () => {
    Promise.resolve(api.OpenPage(info.pageUrl)).catch(() => {});
  };

  const install = async () => {
    setBusy(true);
    setError('');
    setCancelled(false);
    try {
      await api.Install();
      // On success the app quits; stay in the busy state until it does.
    } catch (e) {
      const msg = errText(e).replace(/^Error:\s*/, '');
      if (msg.startsWith('manual:')) openPage();
      else if (msg.startsWith('cancelled:')) setCancelled(true);
      else setError(msg);
      setBusy(false);
    }
  };

  return { busy, error, cancelled, install, openPage };
}

export function UpdateButtons({ info, onLater }: { info: Info; onLater?: () => void }) {
  const t = useT();
  const { busy, error, cancelled, install, openPage } = useUpdateActions(info);
  const failed = error !== '' || cancelled;
  return (
    <>
      {error && <span role="alert">{t('update.failed', { message: error })}</span>}
      {cancelled && <span role="alert">{t('update.cancelled')}</span>}
      {info.installable ? (
        <button className="btn" disabled={busy} onClick={install}>
          {busy ? t('update.installing') : failed ? t('app.retry') : t('update.install')}
        </button>
      ) : (
        <button className="btn" onClick={openPage}>
          {t('update.download')}
        </button>
      )}
      <button className="btn" disabled={busy} onClick={openPage}>
        {t('update.notes')}
      </button>
      {onLater && (
        <button className="btn" disabled={busy} onClick={onLater}>
          {t('update.later')}
        </button>
      )}
    </>
  );
}

export default function UpdateBanner({ info }: { info: Info | null }) {
  const t = useT();
  const [hidden, setHidden] = useState(false);
  if (!info || !info.available || info.skipped || hidden) return null;
  const later = () => {
    setHidden(true);
    Promise.resolve(api.Skip(info.latest)).catch(() => {});
  };
  return (
    <div className="banner info" role="status">
      <span>{t('update.available', { version: info.latest })}</span>
      <span className="banner-actions">
        <UpdateButtons info={info} onLater={later} />
      </span>
    </div>
  );
}
