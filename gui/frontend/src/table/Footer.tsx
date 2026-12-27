import { tp, useT } from '../i18n';
import { formatSize } from './model';

interface Props {
  count: number;
  bytes: number;
  selected: number;
  onDelete: () => void;
  onDeleteData: () => void;
  onMove: () => void;
  onMoveSession: () => void;
}

export default function Footer({ count, bytes, selected, onDelete, onDeleteData, onMove, onMoveSession }: Props) {
  const t = useT();
  return (
    <div className="foot">
      <span className="bulk">
        {selected > 0 && (
          <>
            <b>{tp('footer.selected', selected)}</b>
            <button className="link danger" onClick={onDelete}>
              {t('bulk.delete')}
            </button>
            <button className="link danger" onClick={onDeleteData}>
              {t('bulk.deleteData')}
            </button>
            <button className="link" onClick={onMove}>
              {t('bulk.move')}
            </button>
            <button className="link" onClick={onMoveSession}>
              {t('bulk.moveSession')}
            </button>
          </>
        )}
      </span>
      <span>{tp('footer.totals', count, { size: formatSize(bytes) })}</span>
    </div>
  );
}
