import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('../api');
import * as api from '../api';
import { setLanguage } from '../i18n';
import UpdateBanner from './UpdateBanner';
import AppTab from '../settings/AppTab';

const info = (over: Record<string, unknown> = {}) =>
  ({ current: '0.3.0', latest: '0.3.1', pageUrl: 'https://x/rel', available: true, installable: true, skipped: false, error: '', ...over }) as never;

beforeEach(() => {
  setLanguage('en');
  vi.resetAllMocks();
  vi.mocked(api.Install).mockResolvedValue(undefined);
  vi.mocked(api.OpenPage).mockResolvedValue(undefined);
  vi.mocked(api.Skip).mockResolvedValue(undefined);
});

describe('UpdateBanner', () => {
  it('is hidden when not available or skipped', () => {
    const a = render(<UpdateBanner info={info({ available: false })} />);
    expect(a.container.textContent).toBe('');
    const b = render(<UpdateBanner info={info({ skipped: true })} />);
    expect(b.container.textContent).toBe('');
  });

  it('Update calls Install', async () => {
    render(<UpdateBanner info={info()} />);
    expect(screen.getByText('Version 0.3.1 is available')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Update' }));
    await waitFor(() => expect(api.Install).toHaveBeenCalled());
  });

  it('a manual: error opens the release page', async () => {
    vi.mocked(api.Install).mockRejectedValue('manual: not installable');
    render(<UpdateBanner info={info()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Update' }));
    await waitFor(() => expect(api.OpenPage).toHaveBeenCalledWith('https://x/rel'));
  });

  it('another error is shown inline with Retry', async () => {
    vi.mocked(api.Install).mockRejectedValue(new Error('bad signature'));
    render(<UpdateBanner info={info()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Update' }));
    expect(await screen.findByText('Update failed: bad signature')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Retry' })).toBeTruthy();
    expect(api.OpenPage).not.toHaveBeenCalled();
  });

  it('the install error is an alert', async () => {
    vi.mocked(api.Install).mockRejectedValue(new Error('bad signature'));
    render(<UpdateBanner info={info()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Update' }));
    expect((await screen.findByRole('alert')).textContent).toBe('Update failed: bad signature');
  });

  it('a cancelled: error says the update was cancelled', async () => {
    vi.mocked(api.Install).mockRejectedValue('cancelled: the update was cancelled');
    render(<UpdateBanner info={info()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Update' }));
    expect((await screen.findByRole('alert')).textContent).toBe('The update was cancelled');
    expect(screen.getByRole('button', { name: 'Retry' })).toBeTruthy();
    expect(api.OpenPage).not.toHaveBeenCalled();
  });

  it('shows Downloading… and disables the buttons while installing', async () => {
    let finish: (v?: unknown) => void = () => {};
    vi.mocked(api.Install).mockReturnValue(new Promise((r) => (finish = r)) as never);
    render(<UpdateBanner info={info()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Update' }));
    const busy = (await screen.findByRole('button', { name: 'Downloading…' })) as HTMLButtonElement;
    expect(busy.disabled).toBe(true);
    expect((screen.getByRole('button', { name: 'Release notes' }) as HTMLButtonElement).disabled).toBe(true);
    expect((screen.getByRole('button', { name: 'Later' }) as HTMLButtonElement).disabled).toBe(true);
    finish();
  });

  it('Later skips the version and hides the banner', async () => {
    render(<UpdateBanner info={info()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Later' }));
    await waitFor(() => expect(api.Skip).toHaveBeenCalledWith('0.3.1'));
    await waitFor(() => expect(screen.queryByText('Version 0.3.1 is available')).toBeNull());
  });

  it('Release notes opens the page', () => {
    render(<UpdateBanner info={info()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Release notes' }));
    expect(api.OpenPage).toHaveBeenCalledWith('https://x/rel');
  });

  it('not installable shows Download that opens the page', () => {
    render(<UpdateBanner info={info({ installable: false })} />);
    expect(screen.queryByRole('button', { name: 'Update' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Download' }));
    expect(api.OpenPage).toHaveBeenCalledWith('https://x/rel');
    expect(api.Install).not.toHaveBeenCalled();
  });
});

describe('Settings updates section', () => {
  beforeEach(() => {
    vi.mocked(api.GetToolConfig).mockResolvedValue({ claudeDir: '', language: '', terminal: '' } as never);
    vi.mocked(api.SetToolConfig).mockResolvedValue(undefined);
    vi.mocked(api.Backups).mockResolvedValue([]);
    vi.mocked(api.Profiles).mockResolvedValue({ active: '', defaultDir: '/h/.claude', profiles: [] } as never);
    vi.mocked(api.Version).mockResolvedValue('0.3.0');
  });

  it('shows the version and saves autoUpdateCheck=false', async () => {
    render(<AppTab onProfilesChanged={() => {}} />);
    expect(await screen.findByText('Current version: 0.3.0')).toBeTruthy();
    const box = screen.getByLabelText('Check for updates automatically') as HTMLInputElement;
    expect(box.checked).toBe(true);
    fireEvent.click(box);
    await waitFor(() =>
      expect(api.SetToolConfig).toHaveBeenCalledWith({ claudeDir: '', language: '', terminal: '', autoUpdateCheck: false }),
    );
  });

  it('Check now reports up to date', async () => {
    vi.mocked(api.Check).mockResolvedValue(info({ available: false }));
    render(<AppTab onProfilesChanged={() => {}} />);
    fireEvent.click(await screen.findByRole('button', { name: 'Check now' }));
    expect(await screen.findByText('You have the latest version')).toBeTruthy();
    expect(api.Check).toHaveBeenCalledWith(true);
  });

  it('Check now offers the update', async () => {
    vi.mocked(api.Check).mockResolvedValue(info());
    render(<AppTab onProfilesChanged={() => {}} />);
    fireEvent.click(await screen.findByRole('button', { name: 'Check now' }));
    expect(await screen.findByText('Version 0.3.1 is available')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Update' }));
    await waitFor(() => expect(api.Install).toHaveBeenCalled());
  });

  it('Check now shows the error as an alert', async () => {
    vi.mocked(api.Check).mockResolvedValue(info({ available: false, error: 'offline' }));
    render(<AppTab onProfilesChanged={() => {}} />);
    fireEvent.click(await screen.findByRole('button', { name: 'Check now' }));
    expect((await screen.findByRole('alert')).textContent).toBe('offline');
  });

  it('shows Downloading… and disables the buttons while installing', async () => {
    vi.mocked(api.Check).mockResolvedValue(info());
    vi.mocked(api.Install).mockReturnValue(new Promise(() => {}) as never);
    render(<AppTab onProfilesChanged={() => {}} />);
    fireEvent.click(await screen.findByRole('button', { name: 'Check now' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Update' }));
    const busy = (await screen.findByRole('button', { name: 'Downloading…' })) as HTMLButtonElement;
    expect(busy.disabled).toBe(true);
    expect((screen.getByRole('button', { name: 'Release notes' }) as HTMLButtonElement).disabled).toBe(true);
  });
});
