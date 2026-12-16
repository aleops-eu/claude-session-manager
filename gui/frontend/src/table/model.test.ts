import { describe, expect, it } from 'vitest';
import type { uiapi } from '../api';
import {
  DEFAULT_SORT,
  displayName,
  filterRows,
  formatSize,
  homeFromConfigDir,
  shortPath,
  sortRows,
  type SortCol,
} from './model';


function row(p: Partial<uiapi.Row>): uiapi.Row {
  return {
    id: 'aaaa0000-0',
    short: 'aaaa0000',
    name: '',
    firstPrompt: '',
    root: '/r',
    model: 'm',
    created: '2026-01-01T00:00:00Z',
    modified: '2026-01-01T00:00:00Z',
    git: false,
    rootMissing: false,
    running: false,
    recognized: true,
    size: 0,
    messages: 0,
    ...p,
  } as uiapi.Row;
}

const lo = row({
  id: 'a1',
  name: 'alpha',
  root: '/a',
  model: 'haiku',
  created: '2026-01-01T00:00:00Z',
  modified: '2026-01-02T00:00:00Z',
  git: false,
  size: 10,
  messages: 1,
});
const hi = row({
  id: 'b2',
  name: 'Beta',
  root: '/b',
  model: 'opus',
  created: '2026-02-01T00:00:00Z',
  modified: '2026-02-02T00:00:00Z',
  git: true,
  size: 20,
  messages: 2,
});

describe('sortRows', () => {
  const cols: SortCol[] = ['id', 'name', 'root', 'model', 'created', 'modified', 'git', 'size', 'messages'];
  for (const col of cols) {
    it(`sorts by ${col} both ways`, () => {
      expect(sortRows([hi, lo], col, false).map((r) => r.id)).toEqual(['a1', 'b2']);
      expect(sortRows([lo, hi], col, true).map((r) => r.id)).toEqual(['b2', 'a1']);
    });
  }

  it('defaults to modified descending', () => {
    expect(DEFAULT_SORT).toEqual({ col: 'modified', desc: true });
  });

  it('does not mutate the input', () => {
    const input = [hi, lo];
    sortRows(input, 'id', false);
    expect(input[0]).toBe(hi);
  });

  it('sorts names without case and falls back to the first prompt', () => {
    const noName = row({ id: 'c3', firstPrompt: 'zzz' });
    expect(sortRows([noName, hi, lo], 'name', false).map((r) => r.id)).toEqual(['a1', 'b2', 'c3']);
  });
});

describe('filterRows', () => {
  const miss = row({ id: 'm1', name: 'gone', rootMissing: true });
  const run = row({ id: 'r1', name: 'live', running: true, root: '/home/x/proj' });
  const all = [lo, hi, miss, run];

  it('filters by chip', () => {
    expect(filterRows(all, 'all', '')).toHaveLength(4);
    expect(filterRows(all, 'missing', '').map((r) => r.id)).toEqual(['m1']);
    expect(filterRows(all, 'running', '').map((r) => r.id)).toEqual(['r1']);
  });

  it('searches name case-insensitively', () => {
    expect(filterRows(all, 'all', 'BETA').map((r) => r.id)).toEqual(['b2']);
  });

  it('searches the first prompt when there is no name', () => {
    const r = row({ id: 'p1', firstPrompt: 'Summarize this' });
    expect(filterRows([r, lo], 'all', 'summar')).toEqual([r]);
  });

  it('searches path and uid prefix', () => {
    expect(filterRows(all, 'all', 'home/x').map((r) => r.id)).toEqual(['r1']);
    expect(filterRows(all, 'all', 'm1').map((r) => r.id)).toEqual(['m1']);
  });

  it('combines chip and query', () => {
    expect(filterRows(all, 'running', 'alpha')).toEqual([]);
  });
});

describe('displayName', () => {
  it('prefers name, then first prompt', () => {
    expect(displayName(row({ name: 'n', firstPrompt: 'p' }))).toBe('n');
    expect(displayName(row({ firstPrompt: 'p' }))).toBe('p');
    expect(displayName(row({}))).toBe('');
  });
});

describe('formatSize', () => {
  it('formats units', () => {
    expect(formatSize(0)).toBe('0 B');
    expect(formatSize(12)).toBe('12 B');
    expect(formatSize(840 * 1024)).toBe('840 KB');
    expect(formatSize(1.2 * 1024 ** 3)).toBe('1.2 GB');
    expect(formatSize(3.1 * 1024 ** 2)).toBe('3.1 MB');
  });
});

describe('shortPath', () => {
  it('replaces the home prefix', () => {
    expect(shortPath('/Users/a/git/x', '/Users/a')).toBe('~/git/x');
    expect(shortPath('/Users/a', '/Users/a/')).toBe('~');
  });
  it('leaves other paths and does not match sibling prefixes', () => {
    expect(shortPath('/Users/ab/x', '/Users/a')).toBe('/Users/ab/x');
    expect(shortPath('/tmp/x', '/Users/a')).toBe('/tmp/x');
    expect(shortPath('/tmp/x', '')).toBe('/tmp/x');
  });
});

describe('homeFromConfigDir', () => {
  it('strips .claude', () => {
    expect(homeFromConfigDir('/Users/a/.claude')).toBe('/Users/a');
    expect(homeFromConfigDir('/custom/dir')).toBe('');
  });
});
