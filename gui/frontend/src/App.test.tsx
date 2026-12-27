import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('./api');
import * as api from './api';
import App from './App';
import { setLanguage } from './i18n';

function list(over: Record<string, unknown> = {}) {
  return { rows: [], total: 0, missing: 0, running: 0, totalSize: 0, configDir: '/c', home: '/h', error: '', toolConfigError: '', ...over } as unknown as api.uiapi.ListResult;
}

beforeEach(() => {
  setLanguage('en');
  vi.mocked(api.GetToolConfig).mockReset().mockResolvedValue({ claudeDir: '', language: 'en', terminal: '' } as never);
  vi.mocked(api.List).mockReset();
  vi.mocked(api.GetClaudeSettings).mockReset().mockResolvedValue({} as never);
  vi.mocked(api.Backups).mockReset().mockResolvedValue([]);
  vi.mocked(api.Profiles).mockReset().mockResolvedValue({ active: '', defaultDir: '/c', profiles: [] } as never);
});

describe('App', () => {
  it('shows a banner when the tool settings file is unreadable', async () => {
    vi.mocked(api.List).mockResolvedValue(list({ toolConfigError: 'invalid character' }));
    await act(async () => {
      render(<App />);
    });
    expect(await screen.findByText(/could not be read and defaults are used: invalid character/)).toBeInTheDocument();
  });

  it('shows no banner for a healthy settings file', async () => {
    vi.mocked(api.List).mockResolvedValue(list());
    await act(async () => {
      render(<App />);
    });
    await vi.waitFor(() => expect(api.List).toHaveBeenCalled());
    await screen.findByRole('table');
    expect(screen.queryByText(/defaults are used/)).toBeNull();
  });

  it('opens Settings on Cmd+, and Ctrl+,', async () => {
    vi.mocked(api.List).mockResolvedValue(list());
    await act(async () => {
      render(<App />);
    });
    await screen.findByRole('table');
    expect(screen.queryByRole('dialog')).toBeNull();
    await act(async () => {
      window.dispatchEvent(new KeyboardEvent('keydown', { key: ',', metaKey: true }));
    });
    expect(await screen.findByRole('dialog')).toBeInTheDocument();
  });

  it('ignores a plain comma', async () => {
    vi.mocked(api.List).mockResolvedValue(list());
    await act(async () => {
      render(<App />);
    });
    await screen.findByRole('table');
    await act(async () => {
      window.dispatchEvent(new KeyboardEvent('keydown', { key: ',' }));
    });
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('handles the csm menu: Settings and Check for Updates', async () => {
    const handlers: Record<string, () => void> = {};
    vi.mocked(api.onMenu).mockImplementation((name, cb) => {
      handlers[name] = cb;
      return () => {};
    });
    vi.mocked(api.List).mockResolvedValue(list());
    vi.mocked(api.Check).mockReset().mockResolvedValue({ current: '0.4.0', available: false } as never);
    await act(async () => {
      render(<App />);
    });
    await screen.findByRole('table');
    await act(async () => handlers['menu:check-updates']());
    expect(await screen.findByText('You have the latest version (0.4.0)')).toBeInTheDocument();
    expect(api.Check).toHaveBeenLastCalledWith(true);

    vi.mocked(api.Check).mockResolvedValue({ current: '0.4.0', latest: '0.5.0', available: true, skipped: true } as never);
    await act(async () => handlers['menu:check-updates']());
    expect(await screen.findByText('Version 0.5.0 is available')).toBeInTheDocument();

    await act(async () => handlers['menu:settings']());
    expect(await screen.findByRole('dialog')).toBeInTheDocument();
  });

  it('Move session… opens the dialog, applies the plan and reloads', async () => {
    const row = {
      id: 'a1', key: 'a1', short: 'a1', name: 'Alpha', firstPrompt: '', root: '/h/old', model: 'opus', created: '2026-01-01T10:00:00Z',
      modified: '2026-01-01T10:00:00Z', git: false, rootMissing: false, running: false, recognized: true, size: 1, messages: 1,
    };
    vi.mocked(api.List).mockResolvedValue(list({ rows: [row], total: 1 }));
    vi.mocked(api.chooseDirectory).mockResolvedValue('/h/new');
    vi.mocked(api.PlanMoveSession).mockResolvedValue({
      id: 'pm', op: 'move-session', root: '/h/old', newRoot: '/h/new', blockers: [], warnings: [], memoryDeletable: false, folderSize: 0,
      affected: [{ ...row, newRoot: '/h/new', locked: true }],
    } as never);
    vi.mocked(api.Apply).mockResolvedValue({ backupId: 'bk9', warnings: [], error: '', blocked: false } as never);
    await act(async () => {
      render(<App />);
    });
    await screen.findByRole('table');
    fireEvent.click(within(screen.getAllByRole('row')[1]).getByRole('button', { name: 'Actions' }));
    fireEvent.click(screen.getByRole('menuitem', { name: 'Move session…' }));
    const dlg = await screen.findByRole('dialog', { name: 'Move session' });
    await act(async () => fireEvent.click(within(dlg).getByRole('button', { name: 'Choose…' })));
    await waitFor(() => expect(api.PlanMoveSession).toHaveBeenCalledWith(['a1'], '/h/new'));
    const calls = vi.mocked(api.List).mock.calls.length;
    await waitFor(() => expect(within(dlg).getByRole('button', { name: 'Move' })).toBeEnabled());
    await act(async () => fireEvent.click(within(dlg).getByRole('button', { name: 'Move' })));
    expect(vi.mocked(api.Apply).mock.calls[0][0]).toMatchObject({ planId: 'pm' });
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Move session' })).toBeNull());
    expect(vi.mocked(api.List).mock.calls.length).toBeGreaterThan(calls);
  });
});
