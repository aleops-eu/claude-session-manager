import { fireEvent, render, screen, waitFor, act, within } from '@testing-library/react';
import { useState } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('../api');
import * as api from '../api';
import { setLanguage } from '../i18n';
import SettingsDialog from './SettingsDialog';
import ClaudeTab from './ClaudeTab';
import RestoreDialog from '../dialogs/RestoreDialog';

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
  vi.mocked(api.Profiles).mockResolvedValue({ active: '', defaultDir: '/h/.claude', profiles: [] } as never);
  vi.mocked(api.AddProfile).mockResolvedValue(undefined);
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
    const calls = vi.mocked(api.GetClaudeSettings).mock.calls.length;
    fireEvent.click(screen.getAllByRole('button', { name: 'Save' })[0]);
    expect(await screen.findByText('cleanupPeriodDays is too large')).toBeTruthy();
    expect(vi.mocked(api.GetClaudeSettings).mock.calls.length).toBe(calls + 1);
    expect((screen.getByLabelText('cleanupPeriodDays') as HTMLInputElement).value).toBe('30');
    expect(api.SetClaudeSetting).toHaveBeenCalledWith('user', '', 'cleanupPeriodDays', '400');
  });

  it('hides the desktop key in the project scope', async () => {
    render(<ClaudeTab />);
    expect(await screen.findByLabelText('desktopSessionCleanupPeriodDays')).toBeTruthy();
    fireEvent.click(screen.getByLabelText('Project'));
    fireEvent.change(screen.getByLabelText('Project folder'), { target: { value: '/p' } });
    expect(api.GetClaudeSettings).not.toHaveBeenCalledWith('project', '/p');
    fireEvent.blur(screen.getByLabelText('Project folder'));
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

  it('scrolls to the profiles section once it has mounted', async () => {
    const spy = vi.fn();
    const orig = Element.prototype.scrollIntoView;
    Element.prototype.scrollIntoView = spy;
    try {
      render(<SettingsDialog home="/h" initialSection="profiles" onClose={() => {}} onRefresh={() => {}} onDone={() => {}} />);
      await screen.findByLabelText('Name');
      expect(spy).toHaveBeenCalled();
      expect(spy.mock.contexts[0]).toBe(document.getElementById('profiles-section'));
    } finally {
      Element.prototype.scrollIntoView = orig;
    }
  });

  it('opens on the profiles section and changing profiles reloads the list', async () => {
    const onRefresh = vi.fn();
    vi.mocked(api.chooseDirectory).mockResolvedValue('/other/.claude');
    render(<SettingsDialog home="/h" initialSection="profiles" onClose={() => {}} onRefresh={onRefresh} onDone={() => {}} />);
    fireEvent.change(await screen.findByLabelText('Name'), { target: { value: 'p' } });
    fireEvent.click(screen.getByRole('button', { name: 'Choose folder' }));
    await waitFor(() => expect((screen.getByRole('button', { name: 'Add' }) as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(onRefresh).toHaveBeenCalled());
    expect(api.AddProfile).toHaveBeenCalledWith('p', '/other/.claude');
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

describe('RestoreDialog', () => {
  const rplan = (over: Record<string, unknown> = {}) =>
    ({ id: 'p1', op: 'restore-delete', root: '', newRoot: '', affected: [], blockers: [], warnings: [], memoryDeletable: false, folderSize: 0, ...over }) as never;
  const props = (over: Record<string, unknown> = {}) => ({
    backupId: 'bk-1', plan: rplan(), planError: '', home: '/h', onCancel: vi.fn(), onDone: vi.fn(), onRefresh: vi.fn(), ...over,
  });

  it('applies the plan with no consents', async () => {
    vi.mocked(api.Apply).mockResolvedValue({ backupId: '', warnings: [], error: '', blocked: false } as never);
    const p = props();
    render(<RestoreDialog {...p} />);
    fireEvent.click(screen.getByRole('button', { name: 'Restore…' }));
    await waitFor(() => expect(p.onDone).toHaveBeenCalled());
    expect(vi.mocked(api.Apply).mock.calls[0][0]).toMatchObject({ planId: 'p1', consented: [] });
  });

  it('a blocker disables confirm', () => {
    render(<RestoreDialog {...props({ plan: rplan({ blockers: [{ sessionId: '', reason: 'already restored' }] }) })} />);
    expect(screen.getByText('already restored')).toBeTruthy();
    expect((screen.getByRole('button', { name: 'Restore…' }) as HTMLButtonElement).disabled).toBe(true);
  });

  it('a failed Apply refreshes, drops the dead plan and re-plans', async () => {
    vi.mocked(api.Apply).mockResolvedValue({ backupId: '', warnings: [], error: 'boom', blocked: false } as never);
    let resolve!: (p: unknown) => void;
    vi.mocked(api.PlanRestore).mockReturnValue(new Promise((r) => (resolve = r)) as never);
    const p = props();
    render(<RestoreDialog {...p} />);
    fireEvent.click(screen.getByRole('button', { name: 'Restore…' }));
    await waitFor(() => expect(p.onRefresh).toHaveBeenCalled());
    expect(api.PlanRestore).toHaveBeenCalledWith('bk-1');
    expect((screen.getByRole('button', { name: 'Restore…' }) as HTMLButtonElement).disabled).toBe(true);
    resolve(rplan({ id: 'p2' }));
    await waitFor(() => expect((screen.getByRole('button', { name: 'Restore…' }) as HTMLButtonElement).disabled).toBe(false));
  });

  it('restore-move needs every non-locked row ticked', async () => {
    const row = (id: string, locked: boolean) => ({
      id, key: id, short: id, name: `S-${id}`, firstPrompt: '', root: '/a', model: 'm', created: '2026-01-01T10:00:00Z', modified: '2026-01-01T10:00:00Z',
      git: false, rootMissing: false, running: false, recognized: true, size: 1, messages: 1, newRoot: '/b', locked,
    });
    render(<RestoreDialog {...props({ plan: rplan({ op: 'restore-move', root: '/b', newRoot: '/a', affected: [row('a', true), row('b', false)] }) })} />);
    const btn = () => screen.getByRole('button', { name: 'Restore…' }) as HTMLButtonElement;
    expect(btn().disabled).toBe(true);
    fireEvent.click(screen.getByLabelText('S-b'));
    expect(btn().disabled).toBe(false);
  });
});

describe('move-session backups', () => {
  it('labels the op and lists the sessions of a restore-move-session plan', async () => {
    vi.mocked(api.Backups).mockResolvedValue([
      { id: 'bk-1', op: 'move-session', created: '2026-01-02T10:00:00Z', sessions: 1, restored: false, trashedRoot: '' },
    ] as never);
    vi.mocked(api.PlanRestore).mockResolvedValue({
      id: 'p1', op: 'restore-move-session', root: '/h/new', newRoot: '', blockers: [], warnings: [], memoryDeletable: false, folderSize: 0,
      affected: [{
        id: 'a', key: 'a', short: 'a', name: 'S-a', firstPrompt: '', root: '/h/new', model: 'm', created: '2026-01-01T10:00:00Z', modified: '2026-01-01T10:00:00Z',
        git: false, rootMissing: false, running: false, recognized: true, size: 1, messages: 1, newRoot: '/h/old', locked: true,
      }],
    } as never);
    render(<SettingsDialog home="/h" onClose={() => {}} onRefresh={() => {}} onDone={() => {}} />);
    fireEvent.click(screen.getByRole('tab', { name: 'Backups' }));
    expect(await screen.findByText('Move session')).toBeTruthy();
    fireEvent.click(await screen.findByRole('button', { name: 'Restore…' }));
    expect(await screen.findByLabelText('S-a')).toBeTruthy();
    expect(screen.getByText('~/old')).toBeTruthy();
    await waitFor(() => expect((within(screen.getByRole('dialog', { name: 'Restore from backup' })).getByRole('button', { name: 'Restore…' }) as HTMLButtonElement).disabled).toBe(false));
  });
});

describe('Escape with nested dialogs', () => {
  const open = async (onClose: () => void) => {
    vi.mocked(api.Backups).mockResolvedValue([
      { id: 'bk-1', op: 'delete', created: '2026-01-02T10:00:00Z', sessions: 1, restored: false, trashedRoot: '' },
    ] as never);
    vi.mocked(api.PlanRestore).mockResolvedValue({
      id: 'p1', op: 'restore-delete', root: '', newRoot: '', affected: [], blockers: [], warnings: [], memoryDeletable: false, folderSize: 0,
    } as never);
    render(<SettingsDialog home="/h" onClose={onClose} onRefresh={() => {}} onDone={() => {}} />);
    fireEvent.click(screen.getByRole('tab', { name: 'Backups' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Restore…' }));
    await screen.findByRole('dialog', { name: 'Restore from backup' });
  };

  it('closes only the restore dialog', async () => {
    const onClose = vi.fn();
    await open(onClose);
    fireEvent.keyDown(window, { key: 'Escape' });
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Restore from backup' })).toBeNull());
    expect(onClose).not.toHaveBeenCalled();
    expect(screen.getByRole('dialog', { name: 'Settings' })).toBeTruthy();
  });

  it('closes nothing while Apply is pending', async () => {
    const onClose = vi.fn();
    vi.mocked(api.Apply).mockReturnValue(new Promise(() => {}) as never);
    await open(onClose);
    fireEvent.click(screen.getAllByRole('button', { name: 'Restore…' }).slice(-1)[0]);
    fireEvent.keyDown(window, { key: 'Escape' });
    expect(onClose).not.toHaveBeenCalled();
    expect(screen.getByRole('dialog', { name: 'Restore from backup' })).toBeTruthy();
  });
});

describe('AppTab backup retention', () => {
  const renderApp = () => {
    render(<SettingsDialog home="/h" onClose={() => {}} onRefresh={() => {}} onDone={() => {}} />);
    fireEvent.click(screen.getByRole('tab', { name: 'App' }));
    return screen.findByLabelText('Keep backups, days') as Promise<HTMLInputElement>;
  };

  it('shows 30 when unset and the count and total size as a hint', async () => {
    vi.mocked(api.Backups).mockResolvedValue([
      { id: 'a', op: 'delete', created: '2026-01-02T10:00:00Z', sessions: 1, restored: false, trashedRoot: '', size: 1024 },
      { id: 'b', op: 'delete', created: '2026-01-01T10:00:00Z', sessions: 1, restored: false, trashedRoot: '', size: 2048 },
    ] as never);
    expect((await renderApp()).value).toBe('30');
    expect(await screen.findByText('2 backups, 3 KB')).toBeTruthy();
    expect(screen.getByText('Older backups are deleted permanently at startup.')).toBeTruthy();
  });

  it('limits the input to 36500 days', async () => {
    expect((await renderApp()).max).toBe('36500');
  });

  it('a language change during an in-flight days save keeps the new days', async () => {
    let release: () => void = () => {};
    vi.mocked(api.SetToolConfig).mockImplementationOnce(() => new Promise<void>((r) => { release = r; }) as never);
    const input = await renderApp();
    fireEvent.change(input, { target: { value: '9' } });
    fireEvent.keyDown(input, { key: 'Enter' });
    await waitFor(() => expect(api.SetToolConfig).toHaveBeenCalledTimes(1));
    fireEvent.change(screen.getByLabelText('Language'), { target: { value: 'en' } });
    await waitFor(() => expect(api.SetToolConfig).toHaveBeenCalledTimes(2));
    expect(api.SetToolConfig).toHaveBeenLastCalledWith({ ...cfg, backupDays: 9, language: 'en' });
    await act(async () => release());
  });

  it('shows the stored value and saves a new one', async () => {
    vi.mocked(api.GetToolConfig).mockResolvedValue({ ...cfg, backupDays: 14 } as never);
    const input = await renderApp();
    expect(input.value).toBe('14');
    fireEvent.change(input, { target: { value: '7' } });
    fireEvent.blur(input);
    await waitFor(() => expect(api.SetToolConfig).toHaveBeenCalledWith({ ...cfg, backupDays: 7 }));
  });

  it('shows the Go error for -1 and restores the saved value', async () => {
    vi.mocked(api.SetToolConfig).mockRejectedValue(new Error('backupDays must not be negative'));
    const input = await renderApp();
    fireEvent.change(input, { target: { value: '-1' } });
    fireEvent.blur(input);
    expect(await screen.findByText('backupDays must not be negative')).toBeTruthy();
    expect(api.SetToolConfig).toHaveBeenCalledWith({ ...cfg, backupDays: -1 });
    expect(input.value).toBe('30');
  });
});

describe('BackupsTab delete', () => {
  const bk = (id: string, size: number) => ({ id, op: 'delete', created: '2026-01-02T10:00:00Z', sessions: 1, restored: false, trashedRoot: '', size });
  const list = [bk('bk-1', 1024), bk('bk-2', 2048), bk('bk-3', 4096)];
  const open = async () => {
    vi.mocked(api.Backups).mockResolvedValue(list as never);
    render(<SettingsDialog home="/h" onClose={() => {}} onRefresh={() => {}} onDone={() => {}} />);
    fireEvent.click(screen.getByRole('tab', { name: 'Backups' }));
    await screen.findByText('bk-1');
  };
  const selected = () => screen.getByRole('button', { name: 'Delete selected' }) as HTMLButtonElement;

  it('shows sizes; Delete selected is disabled until a row is ticked', async () => {
    await open();
    expect(screen.getByText('4 KB')).toBeTruthy();
    expect(selected().disabled).toBe(true);
    fireEvent.click(screen.getByLabelText('Select bk-2'));
    expect(selected().disabled).toBe(false);
  });

  it('confirms with count and size, deletes the ticked ids and reloads', async () => {
    vi.mocked(api.DeleteBackups).mockResolvedValue({ deleted: ['bk-1', 'bk-2'], error: '' } as never);
    await open();
    fireEvent.click(screen.getByLabelText('Select bk-1'));
    fireEvent.click(screen.getByLabelText('Select bk-2'));
    fireEvent.click(selected());
    expect(await screen.findByText('Move 2 backups (3 KB) to the Trash?')).toBeTruthy();
    const loads = vi.mocked(api.Backups).mock.calls.length;
    fireEvent.click(screen.getByRole('button', { name: 'Move to Trash' }));
    await waitFor(() => expect(api.DeleteBackups).toHaveBeenCalledWith(['bk-1', 'bk-2']));
    await waitFor(() => expect(vi.mocked(api.Backups).mock.calls.length).toBe(loads + 1));
    expect(await screen.findByText('2 backups moved to the Trash.')).toBeTruthy();
    expect(screen.queryByText('Move 2 backups (3 KB) to the Trash?')).toBeNull();
  });

  it('Delete all passes every listed id', async () => {
    vi.mocked(api.DeleteBackups).mockResolvedValue({ deleted: [], error: '' } as never);
    await open();
    fireEvent.click(screen.getByRole('button', { name: 'Delete all' }));
    expect(await screen.findByText('Move 3 backups (7 KB) to the Trash?')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Move to Trash' }));
    await waitFor(() => expect(api.DeleteBackups).toHaveBeenCalledWith(['bk-1', 'bk-2', 'bk-3']));
  });

  it('Cancel calls nothing', async () => {
    await open();
    fireEvent.click(screen.getByRole('button', { name: 'Delete all' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Cancel' }));
    expect(api.DeleteBackups).not.toHaveBeenCalled();
    expect(screen.queryByRole('dialog', { name: 'Delete backups' })).toBeNull();
  });

  it('disables the buttons while deleting', async () => {
    vi.mocked(api.DeleteBackups).mockReturnValue(new Promise(() => {}) as never);
    await open();
    fireEvent.click(screen.getByRole('button', { name: 'Delete all' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Move to Trash' }));
    await waitFor(() => expect((screen.getByRole('button', { name: 'Move to Trash' }) as HTMLButtonElement).disabled).toBe(true));
    expect((screen.getByRole('button', { name: 'Cancel' }) as HTMLButtonElement).disabled).toBe(true);
    expect((screen.getByRole('button', { name: 'Delete all' }) as HTMLButtonElement).disabled).toBe(true);
  });

  it('shows the error of a partial failure and reloads', async () => {
    vi.mocked(api.DeleteBackups).mockResolvedValue({ deleted: ['bk-1'], error: 'bk-2: trash failed' } as never);
    await open();
    fireEvent.click(screen.getByRole('button', { name: 'Delete all' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Move to Trash' }));
    expect(await screen.findByText('bk-2: trash failed')).toBeTruthy();
    expect(screen.queryByRole('dialog', { name: 'Delete backups' })).toBeNull();
  });

  it('shows a rejected call as an error', async () => {
    vi.mocked(api.DeleteBackups).mockRejectedValue(new Error('boom'));
    await open();
    fireEvent.click(screen.getByRole('button', { name: 'Delete all' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Move to Trash' }));
    expect(await screen.findByText('boom')).toBeTruthy();
  });
});

describe('AppTab backup days edge cases', () => {
  const renderApp = () => {
    const r = render(<SettingsDialog home="/h" onClose={() => {}} onRefresh={() => {}} onDone={() => {}} />);
    fireEvent.click(screen.getByRole('tab', { name: 'App' }));
    return screen.findByLabelText('Keep backups, days').then((i) => ({ input: i as HTMLInputElement, ...r }));
  };

  it.each(['', 'abc', '1.5'])('%j is reverted without calling SetToolConfig', async (v) => {
    const { input } = await renderApp();
    fireEvent.change(input, { target: { value: v } });
    fireEvent.blur(input);
    expect(api.SetToolConfig).not.toHaveBeenCalled();
    expect(input.value).toBe('30');
  });

  it('Escape saves an unsaved days edit once', async () => {
    const Host = () => {
      const [open, setOpen] = useState(true);
      return open ? <SettingsDialog home="/h" onClose={() => setOpen(false)} onRefresh={() => {}} onDone={() => {}} /> : null;
    };
    render(<Host />);
    fireEvent.click(screen.getByRole('tab', { name: 'App' }));
    fireEvent.change(await screen.findByLabelText('Keep backups, days'), { target: { value: '9' } });
    fireEvent.keyDown(window, { key: 'Escape' });
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(api.SetToolConfig).toHaveBeenCalledTimes(1);
    expect(api.SetToolConfig).toHaveBeenCalledWith({ ...cfg, backupDays: 9 });
  });

  it('unmounting with an edited value saves it once', async () => {
    const { input, unmount } = await renderApp();
    fireEvent.change(input, { target: { value: '9' } });
    unmount();
    expect(api.SetToolConfig).toHaveBeenCalledTimes(1);
    expect(api.SetToolConfig).toHaveBeenCalledWith({ ...cfg, backupDays: 9 });
  });

  it('Enter then blur saves once', async () => {
    const { input } = await renderApp();
    fireEvent.change(input, { target: { value: '9' } });
    fireEvent.keyDown(input, { key: 'Enter' });
    fireEvent.blur(input);
    await waitFor(() => expect(api.SetToolConfig).toHaveBeenCalled());
    expect(api.SetToolConfig).toHaveBeenCalledTimes(1);
  });

  it('the summary is reloaded when the App tab is shown again', async () => {
    const one = { id: 'a', op: 'delete', created: '2026-01-02T10:00:00Z', sessions: 1, restored: false, trashedRoot: '', size: 1024 };
    vi.mocked(api.Backups).mockResolvedValue([one] as never);
    await renderApp();
    expect(await screen.findByText('1 backup, 1 KB')).toBeTruthy();
    fireEvent.click(screen.getByRole('tab', { name: 'Backups' }));
    vi.mocked(api.Backups).mockResolvedValue([]);
    fireEvent.click(screen.getByRole('tab', { name: 'App' }));
    expect(await screen.findByText('0 backups, 0 B')).toBeTruthy();
  });

  it('turns Remote Control for all sessions on in user settings only', async () => {
    vi.mocked(api.SetClaudeSetting).mockResolvedValue(undefined);
    render(<ClaudeTab />);
    const box = (await screen.findByLabelText('remoteControlAtStartup')) as HTMLInputElement;
    expect(box.checked).toBe(false);
    fireEvent.click(box);
    await vi.waitFor(() => expect(api.SetClaudeSetting).toHaveBeenCalledWith('user', '', 'remoteControlAtStartup', 'true'));
  });
});
