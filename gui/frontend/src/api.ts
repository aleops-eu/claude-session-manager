// Thin wrapper over the Wails-generated bindings. Components import only from
// here so tests can replace the whole backend with vi.mock('./api').
import { ChooseDirectory } from '../wailsjs/go/main/Dialogs';

export {
  Apply,
  Backups,
  CleanupPreview,
  DeleteBackups,
  Details,
  GetClaudeSettings,
  GetToolConfig,
  List,
  Open,
  AddProfile,
  Profiles,
  RemoveProfile,
  RenameProfile,
  SwitchProfile,
  PlanDelete,
  PlanDeleteWithData,
  PlanMove,
  PlanMoveInto,
  PlanRename,
  PlanRestore,
  Reveal,
  SetClaudeSetting,
  SetToolConfig,
} from '../wailsjs/go/uiapi/Service';

export { Check, Install, OpenPage, Skip, Version } from '../wailsjs/go/main/Updater';

export { uiapi, toolconfig, main } from '../wailsjs/go/models';

/** Native folder picker; resolves to '' when the user cancels. */
export function chooseDirectory(title: string): Promise<string> {
  return ChooseDirectory(title);
}
