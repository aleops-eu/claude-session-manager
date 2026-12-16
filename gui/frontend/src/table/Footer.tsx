import { useT } from '../i18n';
import { formatSize } from './model';

interface Props {
  count: number;
  bytes: number;
  selected: number;
  onDelete: () => void;
  onDeleteData: () => void;
  onMove: () => void;
}

export default function Footer({ count, bytes, selected, onDelete, onDeleteData, onMove }: Props) {
  const t = useT();
  return (
    <div className="foot">
      <span className="bulk">
        {selected > 0 && (
          <>
            <b>{t('footer.selected', { count: selected })}</b>
            <button className="link danger" onClick={onDelete}>
              {t('bulk.delete')}
            </button>
            <button className="link danger" onClick={onDeleteData}>
              {t('bulk.deleteData')}
            </button>
            <button className="link" onClick={onMove}>
              {t('bulk.move')}
            </button>
          </>
        )}
      </span>
      <span>{t('footer.totals', { count, size: formatSize(bytes) })}</span>
    </div>
  );
}
