import { useEffect, useState } from 'react';
import * as api from '../api';
import { useT } from '../i18n';
import { formatDate, formatSize, shortPath } from '../table/model';
import Dialog, { errText } from '../dialogs/Dialog';
import './details.css';

interface Props {
  id: string;
  home: string;
  onClose: () => void;
  onError: (message: string) => void;
}

/** Full information about one session. */
export default function DetailsDialog({ id, home, onClose, onError }: Props) {
  const t = useT();
  const [d, setD] = useState<api.uiapi.Details | null>(null);
  const [error, setError] = useState('');
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    api.Details(id).then(setD, (e) => setError(errText(e)));
  }, [id]);

  const copy = () => {
    navigator.clipboard
      .writeText(d?.id ?? id)
      .then(() => setCopied(true), (e) => onError(errText(e)));
  };
  const act = (fn: (id: string) => Promise<void>) => fn(id).catch((e) => onError(errText(e)));

  const models = d && d.models && d.models.length > 0 ? d.models.join(', ') : d?.model ?? '';
  return (
    <Dialog
      title={t('details.title')}
      onCancel={onClose}
      buttons={
        <>
          <button className="b" onClick={() => act(api.Reveal)} disabled={!d || d.rootMissing}>
            {t('details.reveal')}
          </button>
          <button className="b" onClick={() => act(api.Open)} disabled={!d || !d.recognized || d.rootMissing}>
            {t('menu.open')}
          </button>
          <button className="b pri" onClick={onClose}>
            {t('details.close')}
          </button>
        </>
      }
    >
      {error && <div className="warn" role="alert">{error}</div>}
      {!d && !error && <div className="sub">{t('app.loading')}</div>}
      {d && (
        <dl className="details">
          <dt>{t('details.uid')}</dt>
          <dd>
            <span className="mono">{d.id}</span>{' '}
            <button className="b small" onClick={copy}>
              {copied ? t('details.copied') : t('details.copy')}
            </button>
          </dd>
          <dt>{t('col.name')}</dt>
          <dd>{d.name || t('table.noName')}</dd>
          <dt>{t('col.path')}</dt>
          <dd className="mono" title={d.root}>
            {d.rootMissing && <span title={t('table.rootMissing')}>⚠ </span>}
            {d.root ? shortPath(d.root, home) : '—'}
          </dd>
          <dt>{t('details.gitBranch')}</dt>
          <dd>{d.gitBranch || '—'}</dd>
          <dt>{t('details.models')}</dt>
          <dd>{models || '—'}</dd>
          <dt>{t('col.created')}</dt>
          <dd>{formatDate(d.created)}</dd>
          <dt>{t('col.modified')}</dt>
          <dd>{formatDate(d.modified)}</dd>
          <dt>{t('col.messages')}</dt>
          <dd>{d.messages}</dd>
          <dt>{t('col.size')}</dt>
          <dd>{formatSize(d.size)}</dd>
          <dt>{t('details.version')}</dt>
          <dd>{d.version || '—'}</dd>
          <dt>{t('details.firstPrompt')}</dt>
          <dd className="prompt">{d.firstPrompt || '—'}</dd>
        </dl>
      )}
    </Dialog>
  );
}
