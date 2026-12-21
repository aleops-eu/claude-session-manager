import type { uiapi } from '../api';

/** True only when nothing blocks the plan and every affected session is checked. */
export function canConfirm(plan: uiapi.PlanDTO, checked: Set<string>): boolean {
  if ((plan.blockers ?? []).length > 0) return false;
  return (plan.affected ?? []).every((a) => a.locked || checked.has(a.key));
}

/** The sessions the user selected themselves start checked (and stay locked). */
export function initialChecked(plan: uiapi.PlanDTO): Set<string> {
  return new Set((plan.affected ?? []).filter((a) => a.locked).map((a) => a.key));
}
