import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('../api');
import * as api from '../api';
import { setLanguage } from '../i18n';
import AffectedDialog from './AffectedDialog';
import RenameDialog from './RenameDialog';
import DeleteDialog from './DeleteDialog';
import { MoveDialog } from './MoveDialogs';

function aff(id: string, over: Record<string, unknown> = {}) {
  return {
    id, short: id, name: `S-${id}`, firstPrompt: '', root: '/Users/a/proj', model: 'opus',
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

beforeEach(() => {
  setLanguage('en');
  vi.mocked(api.Apply).mockReset();
  vi.mocked(api.PlanRename).mockReset();
  vi.mocked(api.PlanDelete).mockReset();
  vi.mocked(api.PlanMove).mockReset();
});

describe('AffectedDialog', () => {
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
    expect(api.Apply).toHaveBeenCalledWith(expect.objectContaining({ planId: 'p1', consented: ['a', 'b', 'c'] }));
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

  it('stays open on a blocked result, shows the text, refreshes and re-plans', async () => {
    vi.mocked(api.Apply).mockResolvedValue({ backupId: '', warnings: [], error: 'session b is running', blocked: true } as never);
    const p = renderAffected();
    fireEvent.click(screen.getByRole('button', { name: 'Select all' }));
    fireEvent.click(confirmBtn());
    expect(await screen.findByText('session b is running')).toBeInTheDocument();
    expect(p.onDone).not.toHaveBeenCalled();
    await waitFor(() => expect(p.onRefresh).toHaveBeenCalled());
    await waitFor(() => expect(p.replan).toHaveBeenCalled());
    await waitFor(() => expect(confirmBtn()).toBeEnabled());
  });

  it('shows plan blockers and never enables confirm', () => {
    renderAffected({ plan: mkPlan({ blockers: [{ sessionId: 'b', reason: 'Session b is running' }] }) });
    fireEvent.click(screen.getByRole('button', { name: 'Select all' }));
    expect(screen.getByText('Session b is running')).toBeInTheDocument();
    expect(confirmBtn()).toBeDisabled();
  });
});

describe('MoveDialog', () => {
  it('re-plans after the path changes (debounced) and picks a folder', async () => {
    const plan = mkPlan({ op: 'move', newRoot: '/Users/a/proj', affected: [aff('a', { locked: true, newRoot: '/Users/a/proj' })] });
    vi.mocked(api.PlanMove).mockResolvedValue(plan);
    vi.mocked(api.chooseDirectory).mockResolvedValue('/Users/a/new');
    render(<MoveDialog id="a" currentRoot="/Users/a/proj" home="/Users/a" onCancel={noop} onDone={noop} onRefresh={noop} />);
    const input = await screen.findByLabelText('To');
    vi.useFakeTimers();
    fireEvent.change(input, { target: { value: '/x/y' } });
    expect(api.PlanMove).toHaveBeenCalledTimes(1);
    await act(async () => vi.advanceTimersByTime(299));
    expect(api.PlanMove).toHaveBeenCalledTimes(1);
    await act(async () => vi.advanceTimersByTime(2));
    expect(api.PlanMove).toHaveBeenLastCalledWith('a', '/x/y');
    vi.useRealTimers();
    fireEvent.click(screen.getByRole('button', { name: 'Choose…' }));
    await waitFor(() => expect(screen.getByLabelText('To')).toHaveValue('/Users/a/new'));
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
