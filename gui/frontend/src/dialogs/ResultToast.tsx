import { useT } from '../i18n';
import type { Applied } from './Dialog';

interface Props {
  result: Applied;
  onDismiss: () => void;
}

export default function ResultToast({ result, onDismiss }: Props) {
  const t = useT();
  return (
    <div className="toast result-toast" role="status">
      <div>
        <div>{result.backupId ? t('toast.doneBackup', { id: result.backupId }) : t('toast.done')}</div>
        {result.warnings.map((w, i) => (
          <div key={i} className="toast-warn">
            {w}
          </div>
        ))}
      </div>
      <button className="link" onClick={onDismiss}>
        {t('app.dismiss')}
      </button>
    </div>
  );
}
