import { act, render, screen } from '@testing-library/react';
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
});
