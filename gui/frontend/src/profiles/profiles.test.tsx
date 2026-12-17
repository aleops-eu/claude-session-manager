import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('../api');
import * as api from '../api';
import { setLanguage } from '../i18n';
import ProfileSwitcher from './ProfileSwitcher';
import ProfilesSection from './ProfilesSection';
import BackupsTab from '../settings/BackupsTab';

const dto = (active = '') =>
  ({ active, defaultDir: '/home/.claude', profiles: [{ name: 'work', claudeDir: '/w/.claude' }, { name: 'lab', claudeDir: '/l/.claude' }] }) as never;

beforeEach(() => {
  setLanguage('en');
  vi.resetAllMocks();
  vi.mocked(api.Profiles).mockResolvedValue(dto());
  vi.mocked(api.SwitchProfile).mockResolvedValue(undefined);
  vi.mocked(api.AddProfile).mockResolvedValue(undefined);
  vi.mocked(api.RemoveProfile).mockResolvedValue(undefined);
  vi.mocked(api.RenameProfile).mockResolvedValue(undefined);
});

function sw(over: Record<string, unknown> = {}) {
  const props = { reloadKey: 0, onSwitched: vi.fn(), onManage: vi.fn(), onError: vi.fn(), ...over };
  render(<ProfileSwitcher {...(props as unknown as React.ComponentProps<typeof ProfileSwitcher>)} />);
  return props;
}

describe('ProfileSwitcher', () => {
  it('shows the active profile name and switches', async () => {
    vi.mocked(api.Profiles).mockResolvedValue(dto('work'));
    const p = sw();
    const btn = await screen.findByRole('button', { name: /work/ });
    fireEvent.click(btn);
    expect(screen.getByRole('menu')).toBeTruthy();
    fireEvent.click(screen.getByRole('menuitemradio', { name: /lab/ }));
    await waitFor(() => expect(api.SwitchProfile).toHaveBeenCalledWith('lab'));
    await waitFor(() => expect(p.onSwitched).toHaveBeenCalled());
  });

  it('shows Default first and marks the active item', async () => {
    sw();
    fireEvent.click(await screen.findByRole('button', { name: /Default/ }));
    const items = screen.getAllByRole('menuitemradio');
    expect(items[0].textContent).toContain('Default');
    expect(items[0].getAttribute('aria-checked')).toBe('true');
    expect(items[1].getAttribute('aria-checked')).toBe('false');
  });

  it('Escape closes the menu and focuses the button', async () => {
    sw();
    const btn = await screen.findByRole('button', { name: /Default/ });
    fireEvent.click(btn);
    fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' });
    expect(screen.queryByRole('menu')).toBeNull();
    expect(document.activeElement).toBe(btn);
  });

  it('arrow keys move and Enter selects', async () => {
    const p = sw();
    fireEvent.click(await screen.findByRole('button', { name: /Default/ }));
    const menu = screen.getByRole('menu');
    fireEvent.keyDown(menu, { key: 'ArrowDown' });
    fireEvent.keyDown(menu, { key: 'ArrowDown' });
    fireEvent.keyDown(menu, { key: 'Enter' });
    await waitFor(() => expect(api.SwitchProfile).toHaveBeenCalledWith('lab'));
    await waitFor(() => expect(p.onSwitched).toHaveBeenCalled());
  });

  it('Manage profiles… calls onManage', async () => {
    const p = sw();
    fireEvent.click(await screen.findByRole('button', { name: /Default/ }));
    fireEvent.click(screen.getByRole('menuitem', { name: 'Manage profiles…' }));
    expect(p.onManage).toHaveBeenCalled();
  });

  it('reports a switch error', async () => {
    vi.mocked(api.SwitchProfile).mockRejectedValue('boom');
    const p = sw();
    fireEvent.click(await screen.findByRole('button', { name: /Default/ }));
    fireEvent.click(screen.getByRole('menuitemradio', { name: /work/ }));
    await waitFor(() => expect(p.onError).toHaveBeenCalledWith('boom'));
    expect(p.onSwitched).not.toHaveBeenCalled();
  });
});

describe('ProfilesSection', () => {
  it('Add is disabled until name and folder are set, then adds', async () => {
    const changed = vi.fn();
    vi.mocked(api.chooseDirectory).mockResolvedValue('/n/.claude');
    render(<ProfilesSection onProfilesChanged={changed} />);
    const add = (await screen.findByRole('button', { name: 'Add' })) as HTMLButtonElement;
    expect(add.disabled).toBe(true);
    fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'new' } });
    expect(add.disabled).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'Choose folder' }));
    await waitFor(() => expect(add.disabled).toBe(false));
    fireEvent.click(add);
    await waitFor(() => expect(api.AddProfile).toHaveBeenCalledWith('new', '/n/.claude'));
    await waitFor(() => expect(changed).toHaveBeenCalled());
  });

  it('shows a backend error inline', async () => {
    vi.mocked(api.chooseDirectory).mockResolvedValue('/n');
    vi.mocked(api.AddProfile).mockRejectedValue('name already used');
    const changed = vi.fn();
    render(<ProfilesSection onProfilesChanged={changed} />);
    await screen.findByRole('button', { name: 'Add' });
    fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'x' } });
    fireEvent.click(screen.getByRole('button', { name: 'Choose folder' }));
    await waitFor(() => expect((screen.getByRole('button', { name: 'Add' }) as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    expect(await screen.findByText('name already used')).toBeTruthy();
    expect(changed).not.toHaveBeenCalled();
  });

  it('remove asks for confirmation; confirm removes, cancel does not', async () => {
    const changed = vi.fn();
    render(<ProfilesSection onProfilesChanged={changed} />);
    await screen.findByText('work');
    fireEvent.click(screen.getAllByRole('button', { name: 'Remove' })[0]);
    expect(screen.getByText(/The folder stays on disk/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(api.RemoveProfile).not.toHaveBeenCalled();
    fireEvent.click(screen.getAllByRole('button', { name: 'Remove' })[0]);
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Remove' }));
    await waitFor(() => expect(api.RemoveProfile).toHaveBeenCalledWith('work'));
    await waitFor(() => expect(changed).toHaveBeenCalled());
  });

  it('renames inline: Enter saves, Escape cancels', async () => {
    const changed = vi.fn();
    render(<ProfilesSection onProfilesChanged={changed} />);
    await screen.findByText('work');
    fireEvent.click(screen.getAllByRole('button', { name: 'Rename' })[0]);
    fireEvent.keyDown(screen.getByLabelText('Rename'), { key: 'Escape' });
    expect(screen.queryByLabelText('Rename')).toBeNull();
    fireEvent.click(screen.getAllByRole('button', { name: 'Rename' })[0]);
    const input = screen.getByLabelText('Rename');
    fireEvent.change(input, { target: { value: 'job' } });
    fireEvent.keyDown(input, { key: 'Enter' });
    await waitFor(() => expect(api.RenameProfile).toHaveBeenCalledWith('work', 'job'));
    await waitFor(() => expect(changed).toHaveBeenCalled());
  });
});

describe('BackupsTab profiles', () => {
  const backups = [
    { id: 'b1', op: 'delete', created: '2026-01-02T10:00:00Z', sessions: 1, restored: false, size: 1, configDir: '/w/.claude' },
    { id: 'b2', op: 'delete', created: '2026-01-02T10:00:00Z', sessions: 1, restored: false, size: 1, configDir: '/x/.claude' },
    { id: 'b3', op: 'delete', created: '2026-01-02T10:00:00Z', sessions: 1, restored: false, size: 1, configDir: '/home/.claude' },
  ];
  it('labels foreign backups and disables Restore', async () => {
    vi.mocked(api.Backups).mockResolvedValue(backups as never);
    render(<BackupsTab home="/h" configDir="/home/.claude" onRefresh={() => {}} onDone={() => {}} />);
    expect(await screen.findByText('Profile: work')).toBeTruthy();
    expect(screen.getByText('/x/.claude')).toBeTruthy();
    const restores = screen.getAllByRole('button', { name: 'Restore…' }) as HTMLButtonElement[];
    expect(restores.map((b) => b.disabled)).toEqual([true, true, false]);
    expect(restores[0].title).toBe('Switch to this profile to restore');
  });
});
