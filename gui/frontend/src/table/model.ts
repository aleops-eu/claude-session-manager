import type { uiapi } from '../api';

export type Row = uiapi.Row;
export type SortCol =
  | 'id'
  | 'name'
  | 'root'
  | 'model'
  | 'created'
  | 'modified'
  | 'git'
  | 'size'
  | 'messages';
export type Filter = 'all' | 'missing' | 'running';

export const DEFAULT_SORT: { col: SortCol; desc: boolean } = { col: 'modified', desc: true };

/** The session name, or its first prompt when it has none. */
export function displayName(row: Row): string {
  return row.name || row.firstPrompt || '';
}

function time(s: string): number {
  const n = Date.parse(s);
  return Number.isNaN(n) ? 0 : n;
}

function key(row: Row, col: SortCol): string | number {
  switch (col) {
    case 'id':
      return row.id;
    case 'name':
      return displayName(row).toLowerCase();
    case 'root':
      return row.root.toLowerCase();
    case 'model':
      return row.model.toLowerCase();
    case 'created':
      return time(row.created);
    case 'modified':
      return time(row.modified);
    case 'git':
      return row.rootMissing ? 0 : row.git ? 2 : 1;
    case 'size':
      return row.size;
    case 'messages':
      return row.messages;
  }
}

/** Returns a sorted copy; ties are broken by id so the order is stable. */
export function sortRows(rows: Row[], col: SortCol, desc: boolean): Row[] {
  const dir = desc ? -1 : 1;
  return [...rows].sort((a, b) => {
    const ka = key(a, col);
    const kb = key(b, col);
    if (ka < kb) return -dir;
    if (ka > kb) return dir;
    return a.id < b.id ? -1 : a.id > b.id ? 1 : 0;
  });
}

/** Applies the chip filter and a case-insensitive search over name, path and uid. */
export function filterRows(rows: Row[], filter: Filter, query: string): Row[] {
  const q = query.trim().toLowerCase();
  return rows.filter((r) => {
    if (filter === 'missing' && !r.rootMissing) return false;
    if (filter === 'running' && !r.running) return false;
    if (q === '') return true;
    return (
      displayName(r).toLowerCase().includes(q) ||
      r.root.toLowerCase().includes(q) ||
      r.id.toLowerCase().includes(q)
    );
  });
}

/** `1.2 GB`, `840 KB`, `12 B`. */
export function formatSize(bytes: number): string {
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let v = bytes;
  let i = 0;
  while (v >= 1000 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  if (i === 0) return `${Math.round(v)} B`;
  return `${v >= 100 || Number.isInteger(v) ? Math.round(v) : v.toFixed(1)} ${units[i]}`;
}

/** Replaces the home directory prefix with `~`. */
export function shortPath(root: string, home: string): string {
  if (home === '') return root;
  const h = home.replace(/[\\/]+$/, '');
  if (root === h) return '~';
  if (root.startsWith(h + '/') || root.startsWith(h + '\\')) return '~' + root.slice(h.length);
  return root;
}

/** Local time as `YYYY-MM-DD HH:mm`; empty for a missing or invalid date. */
export function formatDate(iso: string): string {
  const d = new Date(iso);
  if (iso === '' || Number.isNaN(d.getTime())) return '';
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}

/** Best-effort home directory: the parent of a `.claude` config folder. */
export function homeFromConfigDir(configDir: string): string {
  const m = configDir.match(/^(.*)[\\/]\.claude[\\/]*$/);
  return m ? m[1] : '';
}

export type Platform = 'mac' | 'windows' | 'other';

export function detectPlatform(): Platform {
  const s = `${navigator.platform ?? ''} ${navigator.userAgent ?? ''}`.toLowerCase();
  if (s.includes('mac')) return 'mac';
  if (s.includes('win')) return 'windows';
  return 'other';
}
