import { useCallback, useEffect, useMemo, useState } from 'react';
import * as api from '../api';
import { useT } from '../i18n';
import Footer from './Footer';
import RowMenu, { type RowAction } from './RowMenu';
import Toolbar from './Toolbar';
import {
  DEFAULT_SORT,
  detectPlatform,
  displayName,
  filterRows,
  formatDate,
  formatSize,
  shortPath,
  sortRows,
  type Filter,
  type Row,
  type SortCol,
} from './model';
import './table.css';

/** Actions the table asks the app to carry out (dialogs live in the app). */
export type TableAction =
  | { kind: 'rename' | 'move' | 'moveSession' | 'delete' | 'deleteData'; ids: string[]; bulk?: boolean }
  | { kind: 'details'; id: string }
  | { kind: 'settings'; section?: 'profiles' };

interface Props {
  result: api.uiapi.ListResult;
  onRefresh: () => void;
  onAction: (a: TableAction) => void;
  onError: (message: string) => void;
}

const COLUMNS: { col: SortCol; key: string }[] = [
  { col: 'id', key: 'col.id' },
  { col: 'name', key: 'col.name' },
  { col: 'root', key: 'col.path' },
  { col: 'model', key: 'col.model' },
  { col: 'created', key: 'col.created' },
  { col: 'modified', key: 'col.modified' },
  { col: 'git', key: 'col.git' },
  { col: 'size', key: 'col.size' },
  { col: 'messages', key: 'col.messages' },
];

function errText(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}

export default function SessionTable({ result, onRefresh, onAction, onError }: Props) {
  const t = useT();
  const platform = useMemo(detectPlatform, []);
  const home = result.home ?? '';
  const rows = useMemo(() => result.rows ?? [], [result.rows]);

  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState<Filter>('all');
  const [sort, setSort] = useState(DEFAULT_SORT);
  const [selected, setSelected] = useState<Set<string>>(new Set());

  const counts = useMemo(
    () => ({
      all: rows.length,
      missing: rows.filter((r) => r.rootMissing).length,
      running: rows.filter((r) => r.running).length,
    }),
    [rows],
  );
  const visible = useMemo(
    () => sortRows(filterRows(rows, filter, query), sort.col, sort.desc),
    [rows, filter, query, sort],
  );
  const selectable = useMemo(() => visible.filter((r) => r.recognized), [visible]);

  // Forget selected sessions that disappeared after a refresh.
  useEffect(() => {
    setSelected((prev) => {
      const ids = new Set(rows.map((r) => r.key));
      const next = new Set([...prev].filter((id) => ids.has(id)));
      return next.size === prev.size ? prev : next;
    });
  }, [rows]);

  const onQuery = useCallback((q: string) => setQuery(q), []);
  // Bulk actions only touch selected rows that are visible and recognized.
  const actionable = useMemo(() => selectable.filter((r) => selected.has(r.key)).map((r) => r.key), [selectable, selected]);
  const allSelected = selectable.length > 0 && selectable.every((r) => selected.has(r.key));

  const toggle = (id: string) =>
    setSelected((prev) => {
      const next = new Set(prev);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  const toggleAll = () =>
    setSelected((prev) => {
      const next = new Set(prev);
      if (allSelected) selectable.forEach((r) => next.delete(r.key));
      else selectable.forEach((r) => next.add(r.key));
      return next;
    });
  const sortBy = (col: SortCol) =>
    setSort((s) => (s.col === col ? { col, desc: !s.desc } : { col, desc: col === 'modified' || col === 'created' || col === 'size' || col === 'messages' }));

  const rowAction = (action: RowAction, row: Row) => {
    switch (action) {
      case 'open':
        api.Open(row.key).catch((e) => onError(errText(e)));
        break;
      case 'reveal':
        api.Reveal(row.key).catch((e) => onError(errText(e)));
        break;
      case 'openRemote':
        api.OpenRemote(row.key).catch((e) => onError(errText(e)));
        break;
      case 'remoteLink':
        api.OpenRemoteLink(row.key).catch((e) => onError(errText(e)));
        break;
      default:
        onAction({ kind: action, ids: [row.key] });
    }
  };

  return (
    <div className="win">
      <Toolbar
        query={query}
        onQuery={onQuery}
        filter={filter}
        onFilter={setFilter}
        counts={counts}
        onRefresh={onRefresh}
        onSettings={() => onAction({ kind: 'settings' })}
        onManageProfiles={() => onAction({ kind: 'settings', section: 'profiles' })}
        onProfileSwitched={onRefresh}
        onError={onError}
        profilesKey={result}
      />
      <div className="scroll">
        <table>
          <thead>
            <tr>
              <th className="chk">
                <input type="checkbox" aria-label={t('table.selectAll')} checked={allSelected} onChange={toggleAll} />
              </th>
              {COLUMNS.map(({ col, key }) => (
                <th
                  key={col}
                  className={sort.col === col ? 'sorted' : undefined}
                  aria-sort={sort.col === col ? (sort.desc ? 'descending' : 'ascending') : 'none'}
                  onClick={() => sortBy(col)}
                >
                  {t(key)}
                  {sort.col === col ? (sort.desc ? ' ▼' : ' ▲') : ''}
                </th>
              ))}
              <th />
            </tr>
          </thead>
          <tbody>
            {visible.map((r) => {
              const name = r.name || r.firstPrompt;
              return (
                <tr
                  key={r.key}
                  className={selected.has(r.key) ? 'sel' : undefined}
                  onDoubleClick={() => onAction({ kind: 'details', id: r.key })}
                >
                  <td className="chk">
                    <input
                      type="checkbox"
                      aria-label={t('table.select', { name: displayName(r) || r.short })}
                      disabled={!r.recognized}
                      checked={selected.has(r.key)}
                      onChange={() => toggle(r.key)}
                    />
                  </td>
                  <td className="mono">{r.short}</td>
                  <td className={r.name ? undefined : 'dim'}>
                    {r.running && <span className="run" title={t('table.running')} />}
                    {r.name ? r.name : name ? `${t('table.noName')} «${name}»` : t('table.noName')}
                    {r.remoteControl && (
                      <button
                        className="rc"
                        title={t('table.remoteControl')}
                        aria-label={t('table.remoteControl')}
                        onClick={() => api.OpenRemoteLink(r.key).catch((e) => onError(errText(e)))}
                        onDoubleClick={(e) => e.stopPropagation()}
                      >
                        RC
                      </button>
                    )}
                  </td>
                  <td className={`path mono${r.rootMissing ? ' miss' : ''}`} title={r.root}>
                    {r.rootMissing && <span title={t('table.rootMissing')}>⚠ </span>}
                    {shortPath(r.root, home)}
                  </td>
                  <td>{r.model}</td>
                  <td>{formatDate(r.created)}</td>
                  <td>{formatDate(r.modified)}</td>
                  <td className={r.rootMissing ? 'dim' : undefined}>{r.rootMissing ? '?' : r.git ? '✓' : '—'}</td>
                  <td>{formatSize(r.size)}</td>
                  <td>{r.messages}</td>
                  <td className="act">
                    <RowMenu row={r} platform={platform} onAction={rowAction} />
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
        {visible.length === 0 && <div className="empty">{t('table.empty')}</div>}
      </div>
      <Footer
        count={visible.length}
        bytes={visible.reduce((n, r) => n + r.size, 0)}
        selected={actionable.length}
        onDelete={() => onAction({ kind: 'delete', ids: actionable })}
        onDeleteData={() => onAction({ kind: 'deleteData', ids: actionable })}
        onMove={() => onAction({ kind: 'move', ids: actionable, bulk: true })}
        onMoveSession={() => onAction({ kind: 'moveSession', ids: actionable, bulk: true })}
      />
    </div>
  );
}
