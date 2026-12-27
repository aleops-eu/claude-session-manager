import { act, fireEvent, render, screen, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { TableAction } from './SessionTable';

vi.mock('../api');
import * as api from '../api';
import SessionTable from './SessionTable';
import { setLanguage } from '../i18n';

function mk(p: Record<string, unknown>) {
  return {
    id: 'id', short: 'id', name: '', firstPrompt: '', root: '/Users/a/p', model: 'opus',
    created: '2026-01-01T10:00:00Z', modified: '2026-01-01T10:00:00Z', git: true,
    rootMissing: false, running: false, recognized: true, size: 1024, messages: 5, key: p.key ?? p.id ?? 'id', ...p,
  };
}

const rows = [
  mk({ id: 'a1', short: 'a1', name: 'Alpha', modified: '2026-03-01T10:00:00Z', size: 2048 }),
  mk({ id: 'b2', short: 'b2', name: 'Zulu', modified: '2026-02-01T10:00:00Z', running: true }),
  mk({ id: 'c3', short: 'c3', firstPrompt: 'hello', modified: '2026-01-01T10:00:00Z', recognized: false, rootMissing: true }),
];
const result = { rows, total: 3, missing: 1, running: 1, totalSize: 0, configDir: '/Users/a/.claude', home: '/Users/a', error: '' } as unknown as api.uiapi.ListResult;

function names(): string[] {
  return screen.getAllByRole('row').slice(1).map((r) => within(r).getAllByRole('cell')[2].textContent ?? '');
}

function setup(onAction: (a: TableAction) => void = () => {}) {
  render(<SessionTable result={result} onRefresh={() => {}} onAction={onAction} onError={() => {}} />);
}

beforeEach(() => {
  setLanguage('en');
  vi.mocked(api.Open).mockReset().mockResolvedValue(undefined);
});

describe('SessionTable', () => {
  it('defaults to modified descending', () => {
    setup();
    expect(names()).toEqual(['Alpha', 'Zulu', '(no name) «hello»']);
  });

  it('sorts by Name on header click and reverses on second click', () => {
    setup();
    fireEvent.click(screen.getByRole('columnheader', { name: /^Name/ }));
    expect(names()).toEqual(['Alpha', '(no name) «hello»', 'Zulu']);
    fireEvent.click(screen.getByRole('columnheader', { name: /^Name/ }));
    expect(names()).toEqual(['Zulu', '(no name) «hello»', 'Alpha']);
  });

  it('Running chip keeps one row', () => {
    setup();
    fireEvent.click(screen.getByRole('button', { name: /^Running/ }));
    expect(names()).toEqual(['Zulu']);
  });

  it('shows the number of selected sessions', () => {
    setup();
    fireEvent.click(screen.getByLabelText('Select Alpha'));
    fireEvent.click(screen.getByLabelText('Select Zulu'));
    expect(screen.getByText('2 selected')).toBeInTheDocument();
  });

  it('disables Rename for an unrecognized row', () => {
    setup();
    const row = screen.getAllByRole('row')[3];
    fireEvent.click(within(row).getByRole('button', { name: 'Actions' }));
    expect(screen.getByRole('menuitem', { name: 'Rename' })).toBeDisabled();
    expect(screen.getByRole('menuitem', { name: 'Open in Claude' })).toBeDisabled();
  });

  it('Rename on a normal row asks the app', () => {
    const onAction = vi.fn();
    setup(onAction);
    fireEvent.click(within(screen.getAllByRole('row')[1]).getByRole('button', { name: 'Actions' }));
    fireEvent.click(screen.getByRole('menuitem', { name: 'Rename' }));
    expect(onAction).toHaveBeenCalledWith({ kind: 'rename', ids: ['a1'] });
  });

  it('disables Open and Reveal when the folder is missing', () => {
    setup();
    fireEvent.click(within(screen.getAllByRole('row')[3]).getByRole('button', { name: 'Actions' }));
    expect(screen.getByRole('menuitem', { name: 'Open in Claude' })).toBeDisabled();
    expect(screen.getByRole('menuitem', { name: /^(Reveal in Finder|Show in Explorer|Show folder)$/ })).toBeDisabled();
  });

  it('disables Open and Reveal when the folder is unknown', () => {
    const unknown = { ...result, rows: [mk({ id: 'u1', short: 'u1', name: 'Nowhere', root: '' })] } as unknown as api.uiapi.ListResult;
    render(<SessionTable result={unknown} onRefresh={() => {}} onAction={() => {}} onError={() => {}} />);
    fireEvent.click(within(screen.getAllByRole('row')[1]).getByRole('button', { name: 'Actions' }));
    const open = screen.getByRole('menuitem', { name: 'Open in Claude' });
    expect(open).toBeDisabled();
    expect(open).toHaveAttribute('title', 'Project folder is unknown');
    expect(screen.getByRole('menuitem', { name: /^(Reveal in Finder|Show in Explorer|Show folder)$/ })).toBeDisabled();
  });

  it('Open calls the API and reports a rejection', async () => {
    const onError = vi.fn();
    vi.mocked(api.Open).mockRejectedValue(new Error('boom'));
    render(<SessionTable result={result} onRefresh={() => {}} onAction={() => {}} onError={onError} />);
    fireEvent.click(within(screen.getAllByRole('row')[1]).getByRole('button', { name: 'Actions' }));
    fireEvent.click(screen.getByRole('menuitem', { name: 'Open in Claude' }));
    expect(api.Open).toHaveBeenCalledWith('a1');
    await vi.waitFor(() => expect(onError).toHaveBeenCalledWith('boom'));
  });

  it('double click opens details', () => {
    const onAction = vi.fn();
    setup(onAction);
    fireEvent.doubleClick(screen.getAllByRole('row')[2]);
    expect(onAction).toHaveBeenCalledWith({ kind: 'details', id: 'b2' });
  });

  it('debounces the search by 150 ms', () => {
    vi.useFakeTimers();
    try {
      setup();
      fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'zulu' } });
      expect(names()).toHaveLength(3);
      act(() => {
        vi.advanceTimersByTime(149);
      });
      expect(names()).toHaveLength(3);
      act(() => {
        vi.advanceTimersByTime(1);
      });
      expect(names()).toEqual(['Zulu']);
    } finally {
      vi.useRealTimers();
    }
  });

  it('shortens paths with the home directory, not the config dir', () => {
    const r = { ...result, configDir: '/opt/proj/.claude', home: '/Users/a' } as api.uiapi.ListResult;
    const { unmount } = render(<SessionTable result={r} onRefresh={() => {}} onAction={() => {}} onError={() => {}} />);
    expect(screen.getAllByText('~/p').length).toBeGreaterThan(0);
    unmount();
    const other = { ...result, home: '/other' } as api.uiapi.ListResult;
    render(<SessionTable result={other} onRefresh={() => {}} onAction={() => {}} onError={() => {}} />);
    expect(screen.getAllByText('/Users/a/p').length).toBeGreaterThan(0);
  });

  it('bulk actions ignore selected rows hidden by the filter', () => {
    const onAction = vi.fn();
    setup(onAction);
    fireEvent.click(screen.getByLabelText('Select Alpha'));
    fireEvent.click(screen.getByLabelText('Select Zulu'));
    fireEvent.click(screen.getByRole('button', { name: /^Running/ }));
    expect(screen.getByText('1 selected')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Delete from Claude' }));
    expect(onAction).toHaveBeenCalledWith({ kind: 'delete', ids: ['b2'] });
  });

  it('drops a selected row that becomes unrecognized after a refresh', () => {
    const onAction = vi.fn();
    const props = { onRefresh: () => {}, onAction, onError: () => {} };
    const { rerender } = render(<SessionTable result={result} {...props} />);
    fireEvent.click(screen.getByLabelText('Select Alpha'));
    fireEvent.click(screen.getByLabelText('Select Zulu'));
    const changed = { ...result, rows: rows.map((r) => (r.id === 'a1' ? { ...r, recognized: false } : r)) } as unknown as api.uiapi.ListResult;
    rerender(<SessionTable result={changed} {...props} />);
    expect(screen.getByText('1 selected')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Move project folders to…' }));
    expect(onAction).toHaveBeenCalledWith({ kind: 'move', ids: ['b2'], bulk: true });
  });

  it('row menu offers Move project folder… and Move session…', () => {
    const onAction = vi.fn();
    setup(onAction);
    fireEvent.click(within(screen.getAllByRole('row')[1]).getByRole('button', { name: 'Actions' }));
    expect(screen.getByRole('menuitem', { name: 'Move project folder…' })).toBeInTheDocument();
    fireEvent.click(screen.getByRole('menuitem', { name: 'Move session…' }));
    expect(onAction).toHaveBeenCalledWith({ kind: 'moveSession', ids: ['a1'] });
  });

  it('bulk Move sessions… passes every selected id', () => {
    const onAction = vi.fn();
    setup(onAction);
    fireEvent.click(screen.getByLabelText('Select Alpha'));
    fireEvent.click(screen.getByLabelText('Select Zulu'));
    fireEvent.click(screen.getByRole('button', { name: 'Move sessions…' }));
    expect(onAction).toHaveBeenCalledWith({ kind: 'moveSession', ids: ['a1', 'b2'], bulk: true });
  });

  it('uses the singular footer for one session', () => {
    setup();
    fireEvent.click(screen.getByRole('button', { name: /^Running/ }));
    expect(screen.getByText(/^1 session · /)).toBeInTheDocument();
  });

  it('keeps one row per copy when a session id sits in two projects', () => {
    const dup = [
      mk({ id: 'd9', key: '-Users-a-dl/d9', short: 'd9', name: 'Copy A', root: '/Users/a/dl', modified: '2026-03-02T10:00:00Z' }),
      mk({ id: 'd9', key: '-Users-a-pay/d9', short: 'd9', name: 'Copy B', root: '/Users/a/pay', modified: '2026-03-01T10:00:00Z' }),
      ...rows,
    ];
    const r1 = { ...result, rows: dup } as unknown as api.uiapi.ListResult;
    const onAction = vi.fn();
    const { rerender } = render(<SessionTable result={r1} onRefresh={() => {}} onAction={onAction} onError={() => {}} />);
    // Re-sort and refresh several times: the keyed rows must not multiply.
    fireEvent.click(screen.getByRole('columnheader', { name: /Name/ }));
    rerender(<SessionTable result={{ ...r1, rows: [...dup].reverse() } as never} onRefresh={() => {}} onAction={onAction} onError={() => {}} />);
    fireEvent.click(screen.getByRole('columnheader', { name: /Name/ }));
    expect(names().filter((n) => n.startsWith('Copy'))).toHaveLength(2);
    fireEvent.click(screen.getByLabelText(/Copy B/));
    fireEvent.doubleClick(screen.getAllByRole('row').find((r) => r.textContent?.includes('Copy B'))!);
    expect(onAction).toHaveBeenCalledWith({ kind: 'details', id: '-Users-a-pay/d9' });
    expect(screen.getByText(/1 selected/)).toBeInTheDocument();
  });

  it('marks Remote Control sessions and opens their link or a remote resume', () => {
    vi.mocked(api.OpenRemoteLink).mockReset().mockResolvedValue(undefined);
    vi.mocked(api.OpenRemote).mockReset().mockResolvedValue(undefined);
    const rc = [mk({ id: 'r1', short: 'r1', name: 'Remote', remoteControl: true }), ...rows];
    render(<SessionTable result={{ ...result, rows: rc } as never} onRefresh={() => {}} onAction={() => {}} onError={() => {}} />);
    const badges = screen.getAllByRole('button', { name: /Remote Control was turned on/ });
    expect(badges).toHaveLength(1);
    fireEvent.click(badges[0]);
    expect(api.OpenRemoteLink).toHaveBeenCalledWith('r1');

    const remoteRow = screen.getAllByRole('row').find((r) => r.textContent?.includes('Remote'))!;
    fireEvent.click(within(remoteRow).getByRole('button', { name: 'Actions' }));
    fireEvent.click(screen.getByRole('menuitem', { name: 'Open with Remote Control' }));
    expect(api.OpenRemote).toHaveBeenCalledWith('r1');

    const plainRow = screen.getAllByRole('row').find((r) => r.textContent?.includes('Alpha'))!;
    fireEvent.click(within(plainRow).getByRole('button', { name: 'Actions' }));
    expect(screen.queryByRole('menuitem', { name: 'Open on claude.ai' })).toBeNull();
  });

  it('does not offer a remote resume for a running session', () => {
    setup();
    const running = screen.getAllByRole('row').find((r) => r.textContent?.includes('Zulu'))!;
    fireEvent.click(within(running).getByRole('button', { name: 'Actions' }));
    expect(screen.getByRole('menuitem', { name: 'Open with Remote Control' })).toBeDisabled();
  });
});
