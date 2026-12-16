import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('../api');
import * as api from '../api';
import { setLanguage } from '../i18n';
import SettingsDialog from './SettingsDialog';
import ClaudeTab from './ClaudeTab';

const cfg = { claudeDir: '', language: '', terminal: '' };
const settings = (over: Record<string, unknown> = {}) =>
  ({ scope: 'user', projectRoot: '', path: '/home/.claude/settings.json', ...over }) as never;

beforeEach(() => {
  setLanguage('en');
  vi.resetAllMocks();
  vi.mocked(api.GetClaudeSettings).mockResolvedValue(settings());
  vi.mocked(api.GetToolConfig).mockResolvedValue(cfg as never);
  vi.mocked(api.Backups).mockResolvedValue([]);
  vi.mocked(api.SetClaudeSetting).mockResolvedValue(undefined);
  vi.mocked(api.SetToolConfig).mockResolvedValue(undefined);
});

const cleanupInput = () => screen.findByLabelText('cleanupPeriodDays');

describe('ClaudeTab', () => {
  it('shows the cleanup preview when the period shrinks below the current one', async () => {
    vi.mocked(api.CleanupPreview).mockResolvedValue({ count: 3, bytes: 2048 } as never);
    render(<ClaudeTab />);
    fireEvent.change(await cleanupInput(), { target: { value: '7' } });
    expect(await screen.findByText('Claude will delete 3 sessions (2 KB) at the next cleanup.')).toBeTruthy();
    expect(api.CleanupPreview).toHaveBeenCalledWith(7);
  });

  it('rejects 0 locally without calling SetClaudeSetting', async () => {
    render(<ClaudeTab />);
    fireEvent.change(await cleanupInput(), { target: { value: '0' } });
    expect(await screen.findByText('Enter a whole number, 1 or more.')).toBeTruthy();
    expect((screen.getAllByRole('button', { name: 'Save' })[0] as HTMLButtonElement).disabled).toBe(true);
    expect(api.SetClaudeSetting).not.toHaveBeenCalled();
  });

  it('saves a value and shows the Go validation error at the field', async () => {
    vi.mocked(api.SetClaudeSetting).mockRejectedValue(new Error('cleanupPeriodDays is too large'));
    render(<ClaudeTab />);
    fireEvent.change(await cleanupInput(), { target: { value: '400' } });
    fireEvent.click(screen.getAllByRole('button', { name: 'Save' })[0]);
    expect(await screen.findByText('cleanupPeriodDays is too large')).toBeTruthy();
    expect(api.SetClaudeSetting).toHaveBeenCalledWith('user', '', 'cleanupPeriodDays', '400');
  });

  it('hides the desktop key in the project scope', async () => {
    render(<ClaudeTab />);
    expect(await screen.findByLabelText('desktopSessionCleanupPeriodDays')).toBeTruthy();
    fireEvent.click(screen.getByLabelText('Project'));
    fireEvent.change(screen.getByLabelText('Project folder'), { target: { value: '/p' } });
    await waitFor(() => expect(api.GetClaudeSettings).toHaveBeenCalledWith('project', '/p'));
    await cleanupInput();
    expect(screen.queryByLabelText('desktopSessionCleanupPeriodDays')).toBeNull();
  });
});

describe('SettingsDialog', () => {
  it('switching the language to Russian re-renders the title', async () => {
    render(<SettingsDialog home="/h" onClose={() => {}} onRefresh={() => {}} onDone={() => {}} />);
    fireEvent.click(screen.getByRole('tab', { name: 'App' }));
    fireEvent.change(await screen.findByLabelText('Language'), { target: { value: 'ru' } });
    expect(await screen.findByRole('dialog', { name: 'Настройки' })).toBeTruthy();
    expect(api.SetToolConfig).toHaveBeenCalledWith({ ...cfg, language: 'ru' });
  });

  it('changing the Claude folder reloads the list', async () => {
    const onRefresh = vi.fn();
    vi.mocked(api.chooseDirectory).mockResolvedValue('/other/.claude');
    render(<SettingsDialog home="/h" onClose={() => {}} onRefresh={onRefresh} onDone={() => {}} />);
    fireEvent.click(screen.getByRole('tab', { name: 'App' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Choose…' }));
    await waitFor(() => expect(onRefresh).toHaveBeenCalled());
    expect(api.SetToolConfig).toHaveBeenCalledWith({ ...cfg, claudeDir: '/other/.claude' });
  });

  it('Restore… plans the restore for the row id', async () => {
    vi.mocked(api.Backups).mockResolvedValue([
      { id: 'bk-1', op: 'delete-data', created: '2026-01-02T10:00:00Z', sessions: 2, restored: false, trashedRoot: '/t' },
      { id: 'bk-2', op: 'delete', created: '2026-01-01T10:00:00Z', sessions: 1, restored: true, trashedRoot: '' },
    ] as never);
    vi.mocked(api.PlanRestore).mockResolvedValue({
      id: 'p9', op: 'restore-delete-data', root: '/t', newRoot: '', affected: [], blockers: [], warnings: [], memoryDeletable: false, folderSize: 0,
    } as never);
    render(<SettingsDialog home="/h" onClose={() => {}} onRefresh={() => {}} onDone={() => {}} />);
    fireEvent.click(screen.getByRole('tab', { name: 'Backups' }));
    const buttons = await screen.findAllByRole('button', { name: 'Restore…' });
    expect((buttons[1] as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(buttons[0]);
    await waitFor(() => expect(api.PlanRestore).toHaveBeenCalledWith('bk-1'));
    expect(await screen.findByText(/Put it back from the Trash/)).toBeTruthy();
  });
});
