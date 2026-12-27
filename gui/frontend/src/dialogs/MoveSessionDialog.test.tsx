import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('../api');
import * as api from '../api';
import { setLanguage } from '../i18n';
import MoveSessionDialog from './MoveSessionDialog';

function aff(id: string, over: Record<string, unknown> = {}) {
  return {
    id, key: id, short: id, name: `S-${id}`, firstPrompt: '', root: '/Users/a/old', model: 'opus',
    created: '2026-01-01T10:00:00Z', modified: '2026-01-02T10:00:00Z', git: true, rootMissing: false,
    running: false, recognized: true, size: 1024, messages: 1, newRoot: '', locked: true, ...over,
  };
}
function plan(id: string, dest: string, over: Record<string, unknown> = {}): api.uiapi.PlanDTO {
  return {
    id, op: 'move-session', root: '/Users/a/old', newRoot: dest, warnings: [], blockers: [], memoryDeletable: false, folderSize: 0,
    affected: [aff('a', { newRoot: dest }), aff('b', { newRoot: dest })], ...over,
  } as unknown as api.uiapi.PlanDTO;
}
function deferred<T>() {
  let resolve!: (v: T) => void;
  const promise = new Promise<T>((r) => (resolve = r));
  return { promise, resolve };
}
const sessions = [
  { key: 'a', label: 'S-a', root: '/Users/a/old' },
  { key: 'b', label: 'S-b', root: '/Users/a/old' },
];
const moveBtn = () => screen.getByRole('button', { name: 'Move' });

function setup(over: Partial<React.ComponentProps<typeof MoveSessionDialog>> = {}) {
  const props = { ids: ['a', 'b'], sessions, home: '/Users/a', onCancel: vi.fn(), onDone: vi.fn(), onRefresh: vi.fn(), ...over };
  render(<MoveSessionDialog {...props} />);
  return props;
}

beforeEach(() => {
  setLanguage('en');
  vi.mocked(api.Apply).mockReset();
  vi.mocked(api.PlanMoveSession).mockReset();
  vi.mocked(api.chooseDirectory).mockReset();
});

describe('MoveSessionDialog', () => {
  it('lists the sessions and explains that files stay put; Move is disabled until a folder is chosen', () => {
    setup();
    expect(screen.getByRole('dialog', { name: 'Move session' })).toBeInTheDocument();
    expect(screen.getByText('S-a')).toBeInTheDocument();
    expect(screen.getByText('S-b')).toBeInTheDocument();
    expect(screen.getByText(/Files on disk are not moved/)).toBeInTheDocument();
    expect(moveBtn()).toBeDisabled();
    expect(api.PlanMoveSession).not.toHaveBeenCalled();
  });

  it('choosing a folder plans for all ids, and Move applies and reports done', async () => {
    vi.mocked(api.chooseDirectory).mockResolvedValue('/Users/a/new');
    vi.mocked(api.PlanMoveSession).mockResolvedValue(plan('p1', '/Users/a/new'));
    vi.mocked(api.Apply).mockResolvedValue({ backupId: 'bk1', warnings: [], error: '', blocked: false } as never);
    const p = setup();
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Choose…' })));
    await waitFor(() => expect(api.PlanMoveSession).toHaveBeenCalledWith(['a', 'b'], '/Users/a/new'));
    expect(screen.getByLabelText('Folder')).toHaveValue('/Users/a/new');
    await waitFor(() => expect(moveBtn()).toBeEnabled());
    await act(async () => fireEvent.click(moveBtn()));
    expect(vi.mocked(api.Apply).mock.calls[0][0]).toMatchObject({ planId: 'p1' });
    expect(p.onDone).toHaveBeenCalledWith({ backupId: 'bk1', warnings: [] });
  });

  it('a blocked plan shows the reason and keeps Move disabled', async () => {
    vi.mocked(api.chooseDirectory).mockResolvedValue('/Users/a/old');
    vi.mocked(api.PlanMoveSession).mockResolvedValue(plan('p1', '/Users/a/old', { blockers: [{ sessionId: 'a', reason: 'already in this folder' }] }));
    setup();
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Choose…' })));
    expect(await screen.findByText('S-a: already in this folder')).toBeInTheDocument();
    expect(moveBtn()).toBeDisabled();
  });

  it('blockers of a multi-session plan name their session; unknown ids fall back to a short id', async () => {
    vi.mocked(api.chooseDirectory).mockResolvedValue('/Users/a/new');
    vi.mocked(api.PlanMoveSession).mockResolvedValue(
      plan('p1', '/Users/a/new', {
        blockers: [
          { sessionId: 'b', reason: 'session is running (pid 7)' },
          { sessionId: '0123456789abcdef', reason: 'gone' },
          { sessionId: '', reason: 'general problem' },
        ],
      }),
    );
    setup();
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Choose…' })));
    expect(await screen.findByText('S-b: session is running (pid 7)')).toBeInTheDocument();
    expect(screen.getByText('01234567: gone')).toBeInTheDocument();
    expect(screen.getByText('general problem')).toBeInTheDocument();
    expect(moveBtn()).toBeDisabled();
  });

  it('only the latest plan counts when the folder changes while planning', async () => {
    const x = deferred<api.uiapi.PlanDTO>();
    const y = deferred<api.uiapi.PlanDTO>();
    vi.mocked(api.PlanMoveSession).mockImplementation(((_: string[], d: string) => (d === '/x' ? x.promise : y.promise)) as never);
    vi.mocked(api.chooseDirectory).mockResolvedValueOnce('/x').mockResolvedValueOnce('/y');
    vi.mocked(api.Apply).mockResolvedValue({ backupId: '', warnings: [], error: '', blocked: false } as never);
    setup();
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Choose…' })));
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Choose…' })));
    await act(async () => y.resolve(plan('pY', '/y')));
    await act(async () => x.resolve(plan('pX', '/x')));
    await waitFor(() => expect(moveBtn()).toBeEnabled());
    await act(async () => fireEvent.click(moveBtn()));
    expect(vi.mocked(api.Apply).mock.calls[0][0]).toMatchObject({ planId: 'pY' });
  });

  it('a failed Apply refreshes and re-plans', async () => {
    vi.mocked(api.chooseDirectory).mockResolvedValue('/n');
    vi.mocked(api.PlanMoveSession).mockResolvedValueOnce(plan('p1', '/n')).mockResolvedValueOnce(plan('p2', '/n'));
    vi.mocked(api.Apply).mockResolvedValue({ backupId: '', warnings: [], error: 'boom', blocked: false } as never);
    const p = setup();
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Choose…' })));
    await waitFor(() => expect(moveBtn()).toBeEnabled());
    await act(async () => fireEvent.click(moveBtn()));
    expect(await screen.findByText('boom')).toBeInTheDocument();
    expect(p.onRefresh).toHaveBeenCalled();
    await waitFor(() => expect(api.PlanMoveSession).toHaveBeenCalledTimes(2));
    expect(p.onDone).not.toHaveBeenCalled();
  });
});
