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
    rootMissing: false, running: false, recognized: true, size: 1024, messages: 5, ...p,
  };
}

const rows = [
  mk({ id: 'a1', short: 'a1', name: 'Alpha', modified: '2026-03-01T10:00:00Z', size: 2048 }),
  mk({ id: 'b2', short: 'b2', name: 'Zulu', modified: '2026-02-01T10:00:00Z', running: true }),
  mk({ id: 'c3', short: 'c3', firstPrompt: 'hello', modified: '2026-01-01T10:00:00Z', recognized: false, rootMissing: true }),
];
const result = { rows, total: 3, missing: 1, running: 1, totalSize: 0, configDir: '/Users/a/.claude', error: '' } as unknown as api.uiapi.ListResult;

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
        vi.advanceTimersByTime(150);
      });
      expect(names()).toEqual(['Zulu']);
    } finally {
      vi.useRealTimers();
    }
  });
});
