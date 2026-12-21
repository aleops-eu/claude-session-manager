import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('../api');
import * as api from '../api';
import { setLanguage } from '../i18n';
import AffectedDialog from './AffectedDialog';
import RenameDialog from './RenameDialog';
import DeleteDialog from './DeleteDialog';
import { DeleteDataDialog, MoveDialog } from './MoveDialogs';

function aff(id: string, over: Record<string, unknown> = {}) {
  return {
    id, key: id, short: id, name: `S-${id}`, firstPrompt: '', root: '/Users/a/proj', model: 'opus',
    created: '2026-01-01T10:00:00Z', modified: '2026-01-02T10:00:00Z', git: true, rootMissing: false,
    running: false, recognized: true, size: 1024, messages: 1, newRoot: '', locked: false, ...over,
  };
}
function mkPlan(over: Record<string, unknown> = {}): api.uiapi.PlanDTO {
  return {
    id: 'p1', op: 'delete-data', root: '/Users/a/proj', newRoot: '', warnings: [], blockers: [],
    memoryDeletable: false, folderSize: 4096,
    affected: [aff('a', { locked: true }), aff('b'), aff('c', { root: '/Users/a/proj/sub' })],
    ...over,
  } as unknown as api.uiapi.PlanDTO;
}

const noop = () => {};
function renderAffected(over: Partial<React.ComponentProps<typeof AffectedDialog>> = {}) {
  const props = {
    mode: 'deleteData' as const, plan: mkPlan(), home: '/Users/a', replan: vi.fn().mockResolvedValue(mkPlan({ id: 'p2' })),
    onCancel: noop, onDone: vi.fn(), onRefresh: vi.fn(), ...over,
  };
  render(<AffectedDialog {...props} />);
  return props;
}
const confirmBtn = () => screen.getByRole('button', { name: /^Delete 3 sessions/ });

afterEach(() => {
  vi.useRealTimers();
});

function deferred<T>() {
  let resolve!: (v: T) => void;
  const promise = new Promise<T>((r) => (resolve = r));
  return { promise, resolve };
}

beforeEach(() => {
  setLanguage('en');
  vi.mocked(api.Apply).mockReset();
  vi.mocked(api.PlanRename).mockReset();
  vi.mocked(api.PlanDelete).mockReset();
  vi.mocked(api.PlanMove).mockReset();
  vi.mocked(api.PlanDeleteWithData).mockReset();
});

describe('AffectedDialog', () => {
  it('shows a lower bound when the folder size walk was capped', () => {
    renderAffected({ plan: mkPlan({ folderSizePartial: true }) });
    expect(screen.getByText(/≥ 4(\.0)? KB/)).toBeInTheDocument();
  });

  it('shows a localized message when the plan expired', async () => {
    vi.mocked(api.Apply).mockResolvedValue({ backupId: '', warnings: [], error: 'plan expired, please retry', blocked: false } as never);
    const p = renderAffected();
    fireEvent.click(screen.getByRole('button', { name: 'Select all' }));
    fireEvent.click(confirmBtn());
    expect(await screen.findByText('This confirmation expired. Please review and try again.')).toBeInTheDocument();
    await waitFor(() => expect(p.replan).toHaveBeenCalled());
  });

  it('keeps confirm disabled until everything is checked, then applies with every id', async () => {
    vi.mocked(api.Apply).mockResolvedValue({ backupId: 'bk1', warnings: [], error: '', blocked: false } as never);
    const p = renderAffected();
    expect(confirmBtn()).toBeDisabled();
    expect(screen.getByLabelText('S-a')).toBeDisabled();
    expect(screen.getByLabelText('S-a')).toBeChecked();
    expect(screen.getByText('(selected)')).toBeInTheDocument();
    expect(screen.getByText('↳ ./sub')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Select all' }));
    expect(confirmBtn()).toBeEnabled();
    fireEvent.click(confirmBtn());
    await waitFor(() => expect(p.onDone).toHaveBeenCalledWith({ backupId: 'bk1', warnings: [] }));
    expect(api.Apply).toHaveBeenCalledWith(expect.objectContaining({ planId: 'p1', consented: expect.arrayContaining(['a', 'b', 'c']) }));
  });

  it('does not apply twice while Apply is pending', async () => {
    let resolve!: (v: unknown) => void;
    vi.mocked(api.Apply).mockReturnValue(new Promise((r) => (resolve = r)) as never);
    renderAffected();
    fireEvent.click(screen.getByRole('button', { name: 'Select all' }));
    fireEvent.click(confirmBtn());
    fireEvent.click(confirmBtn());
    expect(confirmBtn()).toBeDisabled();
    expect(api.Apply).toHaveBeenCalledTimes(1);
    await act(async () => resolve({ backupId: '', warnings: [], error: '', blocked: false }));
  });

  it('stays open on a blocked result and needs fresh acknowledgement for the new plan', async () => {
    vi.mocked(api.Apply)
      .mockResolvedValueOnce({ backupId: '', warnings: [], error: 'session b is running', blocked: true } as never)
      .mockResolvedValueOnce({ backupId: 'bk', warnings: [], error: '', blocked: false } as never);
    const p = renderAffected();
    fireEvent.click(screen.getByRole('button', { name: 'Select all' }));
    fireEvent.click(confirmBtn());
    expect(await screen.findByText('session b is running')).toBeInTheDocument();
    expect(p.onDone).not.toHaveBeenCalled();
    await waitFor(() => expect(p.onRefresh).toHaveBeenCalled());
    await waitFor(() => expect(p.replan).toHaveBeenCalled());
    expect(screen.getByText('session b is running')).toBeInTheDocument();
    expect(confirmBtn()).toBeDisabled();
    fireEvent.click(screen.getByRole('button', { name: 'Select all' }));
    fireEvent.click(confirmBtn());
    await waitFor(() => expect(p.onDone).toHaveBeenCalled());
    expect(api.Apply).toHaveBeenLastCalledWith(expect.objectContaining({ planId: 'p2' }));
  });

  it('shows plan blockers and never enables confirm', () => {
    renderAffected({ plan: mkPlan({ blockers: [{ sessionId: 'b', reason: 'Session b is running' }] }) });
    fireEvent.click(screen.getByRole('button', { name: 'Select all' }));
    expect(screen.getByText('Session b is running')).toBeInTheDocument();
    expect(confirmBtn()).toBeDisabled();
  });
});

describe('MoveDialog', () => {
  const mvPlan = (id: string, newRoot: string) =>
    mkPlan({ id, op: 'move', newRoot, affected: [aff('a', { locked: true, newRoot })] });
  const setup = () => {
    vi.useFakeTimers();
    const onDone = vi.fn();
    render(<MoveDialog id="a" currentRoot="/Users/a/proj" home="/Users/a" onCancel={noop} onDone={onDone} onRefresh={noop} />);
    return onDone;
  };
  const type = async (v: string) => {
    fireEvent.change(screen.getByLabelText('To'), { target: { value: v } });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300);
    });
  };
  const moveBtn = () => screen.getByRole('button', { name: 'Move' });

  it('makes no plan until the path differs from the current folder', async () => {
    setup();
    expect(screen.getByText('Choose a new location.')).toBeInTheDocument();
    expect(api.PlanMove).not.toHaveBeenCalled();
    expect(moveBtn()).toBeDisabled();
    await type('/Users/a/proj');
    expect(api.PlanMove).not.toHaveBeenCalled();
    expect(moveBtn()).toBeDisabled();
  });

  it('keeps confirm disabled while a re-plan is in flight and applies the matching plan', async () => {
    const x = deferred<api.uiapi.PlanDTO>();
    const y = deferred<api.uiapi.PlanDTO>();
    vi.mocked(api.PlanMove).mockImplementation(((_: string, r: string) => (r === '/x' ? x.promise : y.promise)) as never);
    vi.mocked(api.Apply).mockResolvedValue({ backupId: '', warnings: [], error: '', blocked: false } as never);
    const onDone = setup();
    await type('/x');
    expect(moveBtn()).toBeDisabled();
    await act(async () => x.resolve(mvPlan('pX', '/x')));
    expect(moveBtn()).toBeEnabled();
    await type('/y');
    expect(api.PlanMove).toHaveBeenLastCalledWith('a', '/y');
    expect(moveBtn()).toBeDisabled();
    await act(async () => y.resolve(mvPlan('pY', '/y')));
    expect(moveBtn()).toBeEnabled();
    await act(async () => fireEvent.click(moveBtn()));
    expect(api.Apply).toHaveBeenCalledWith(expect.objectContaining({ planId: 'pY' }));
    expect(onDone).toHaveBeenCalled();
  });

  it('uses the latest plan when responses arrive out of order', async () => {
    const y = deferred<api.uiapi.PlanDTO>();
    const z = deferred<api.uiapi.PlanDTO>();
    vi.mocked(api.PlanMove).mockImplementation(((_: string, r: string) => (r === '/y' ? y.promise : z.promise)) as never);
    vi.mocked(api.Apply).mockResolvedValue({ backupId: '', warnings: [], error: '', blocked: false } as never);
    setup();
    await type('/y');
    await type('/z');
    await act(async () => z.resolve(mvPlan('pZ', '/z')));
    await act(async () => y.resolve(mvPlan('pY', '/y')));
    expect(moveBtn()).toBeEnabled();
    await act(async () => fireEvent.click(moveBtn()));
    expect(api.Apply).toHaveBeenCalledWith(expect.objectContaining({ planId: 'pZ' }));
  });

  it('picks a folder with the native dialog', async () => {
    vi.mocked(api.chooseDirectory).mockResolvedValue('/Users/a/new');
    vi.mocked(api.PlanMove).mockResolvedValue(mvPlan('pN', '/Users/a/new'));
    render(<MoveDialog id="a" currentRoot="/Users/a/proj" home="/Users/a" onCancel={noop} onDone={noop} onRefresh={noop} />);
    fireEvent.click(screen.getByRole('button', { name: 'Choose…' }));
    await waitFor(() => expect(screen.getByLabelText('To')).toHaveValue('/Users/a/new'));
  });
});

describe('DeleteDataDialog sequence', () => {
  const two = [
    mkPlan({ id: 'p1', root: '/r1', affected: [aff('a', { locked: true, root: '/r1' })] }),
    mkPlan({ id: 'p2', root: '/r2', affected: [aff('b', { locked: true, root: '/r2' })] }),
  ];
  const del = () => screen.findByRole('button', { name: /^Delete 1 session/ });

  it('skips the first plan and confirms the second', async () => {
    vi.mocked(api.PlanDeleteWithData).mockResolvedValue(two);
    vi.mocked(api.Apply).mockResolvedValue({ backupId: 'bk2', warnings: [], error: '', blocked: false } as never);
    const onDone = vi.fn();
    render(<DeleteDataDialog ids={['a', 'b']} home="/Users/a" onCancel={noop} onDone={onDone} onRefresh={noop} />);
    await del();
    expect(screen.getByRole('dialog')).toHaveAccessibleName('Delete session and project folder? (1/2)');
    fireEvent.click(screen.getByRole('button', { name: 'Skip' }));
    fireEvent.click(await del());
    await waitFor(() => expect(onDone).toHaveBeenCalledWith({ backupId: 'bk2', warnings: [] }));
    expect(api.Apply).toHaveBeenCalledTimes(1);
    expect(api.Apply).toHaveBeenCalledWith(expect.objectContaining({ planId: 'p2' }));
  });

  it('reports the applied result when cancelled after the first', async () => {
    vi.mocked(api.PlanDeleteWithData).mockResolvedValue(two);
    vi.mocked(api.Apply).mockResolvedValue({ backupId: 'bk1', warnings: ['w'], error: '', blocked: false } as never);
    const onDone = vi.fn();
    const onCancel = vi.fn();
    render(<DeleteDataDialog ids={['a', 'b']} home="/Users/a" onCancel={onCancel} onDone={onDone} onRefresh={noop} />);
    fireEvent.click(await del());
    await waitFor(() => expect(screen.getByRole('dialog')).toHaveAccessibleName(/\(2\/2\)/));
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onDone).toHaveBeenCalledWith({ backupId: 'bk1', warnings: ['w'] });
    expect(onCancel).not.toHaveBeenCalled();
  });
});

describe('RenameDialog', () => {
  it('disables confirm for an empty name and submits on Enter', async () => {
    vi.mocked(api.PlanRename).mockResolvedValue(mkPlan({ id: 'r1', op: 'rename', affected: [aff('a', { locked: true })] }));
    vi.mocked(api.Apply).mockResolvedValue({ backupId: '', warnings: [], error: '', blocked: false } as never);
    const onDone = vi.fn();
    render(<RenameDialog id="a" currentName="Old" onCancel={noop} onDone={onDone} onRefresh={noop} />);
    const input = screen.getByLabelText('Session name');
    expect(input).toHaveValue('Old');
    fireEvent.change(input, { target: { value: '  ' } });
    expect(screen.getByRole('button', { name: 'Rename' })).toBeDisabled();
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(api.PlanRename).not.toHaveBeenCalled();
    fireEvent.change(input, { target: { value: 'New' } });
    fireEvent.keyDown(input, { key: 'Enter' });
    await waitFor(() => expect(onDone).toHaveBeenCalled());
    expect(api.PlanRename).toHaveBeenCalledWith('a', 'New');
    expect(api.Apply).toHaveBeenCalledWith(expect.objectContaining({ planId: 'r1', name: 'New' }));
  });
});

describe('DeleteDialog', () => {
  it('offers the memory option only when deletable, off by default', async () => {
    vi.mocked(api.PlanDelete).mockResolvedValue(mkPlan({ op: 'delete', memoryDeletable: true, affected: [aff('a', { locked: true })] }));
    vi.mocked(api.Apply).mockResolvedValue({ backupId: 'b', warnings: [], error: '', blocked: false } as never);
    render(<DeleteDialog ids={['a']} onCancel={noop} onDone={noop} onRefresh={noop} />);
    const box = await screen.findByLabelText(/Also delete project memory/);
    expect(box).not.toBeChecked();
    fireEvent.click(box);
    fireEvent.click(screen.getByRole('button', { name: 'Delete' }));
    await waitFor(() => expect(api.Apply).toHaveBeenCalledWith(expect.objectContaining({ includeMemory: true })));
  });
  it('hides the memory option otherwise', async () => {
    vi.mocked(api.PlanDelete).mockResolvedValue(mkPlan({ op: 'delete', affected: [aff('a', { locked: true })] }));
    render(<DeleteDialog ids={['a']} onCancel={noop} onDone={noop} onRefresh={noop} />);
    await screen.findByRole('button', { name: 'Delete' });
    expect(screen.queryByLabelText(/project memory/)).toBeNull();
  });
});
