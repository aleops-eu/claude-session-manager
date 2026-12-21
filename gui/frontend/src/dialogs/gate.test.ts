import { describe, expect, it } from 'vitest';
import type { uiapi } from '../api';
import { canConfirm, initialChecked } from './gate';

function plan(over: Partial<uiapi.PlanDTO> = {}): uiapi.PlanDTO {
  return {
    id: 'p', op: 'delete-data', root: '/r', newRoot: '', memoryDeletable: false, folderSize: 0,
    warnings: [], blockers: [],
    affected: [
      { id: 'a', key: 'a', locked: true },
      { id: 'b', key: 'b', locked: false },
      { id: 'c', key: 'c', locked: false },
    ],
    ...over,
  } as unknown as uiapi.PlanDTO;
}

describe('gate', () => {
  it('starts with only locked sessions checked', () => {
    expect([...initialChecked(plan())]).toEqual(['a']);
  });
  it('confirms only when every affected session is checked', () => {
    expect(canConfirm(plan(), new Set(['a', 'b']))).toBe(false);
    expect(canConfirm(plan(), new Set(['a', 'b', 'c']))).toBe(true);
  });
  it('treats locked sessions as checked', () => {
    expect(canConfirm(plan(), new Set(['b', 'c']))).toBe(true);
  });
  it('never confirms with a blocker', () => {
    const p = plan({ blockers: [{ sessionId: 'a', reason: 'running' }] as never });
    expect(canConfirm(p, new Set(['a', 'b', 'c']))).toBe(false);
  });
  it('handles null lists from Go', () => {
    expect(canConfirm(plan({ blockers: null as never, affected: null as never }), new Set())).toBe(true);
  });
});
