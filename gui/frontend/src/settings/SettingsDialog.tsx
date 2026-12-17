import { useEffect, useState } from 'react';
import { useT } from '../i18n';
import Dialog, { type Applied } from '../dialogs/Dialog';
import AppTab from './AppTab';
import BackupsTab from './BackupsTab';
import ClaudeTab from './ClaudeTab';
import './settings.css';

type Tab = 'claude' | 'app' | 'backups';

interface Props {
  home: string;
  /** The Claude folder the session list currently shows. */
  configDir?: string;
  initialSection?: 'profiles';
  onClose: () => void;
  onRefresh: () => void;
  onDone: (r: Applied) => void;
}

export default function SettingsDialog({ home, configDir, initialSection, onClose, onRefresh, onDone }: Props) {
  const t = useT();
  const [tab, setTab] = useState<Tab>(initialSection === 'profiles' ? 'app' : 'claude');
  useEffect(() => {
    if (initialSection !== 'profiles') return;
    document.getElementById('profiles-section')?.scrollIntoView?.({ block: 'start' });
  }, [initialSection]);
  const tabs: Tab[] = ['claude', 'app', 'backups'];
  return (
    <Dialog
      title={t('settings.title')}
      className="settings"
      onCancel={onClose}
      buttons={
        <button className="b pri" onClick={onClose}>
          {t('details.close')}
        </button>
      }
    >
      <div className="tabs" role="tablist">
        {tabs.map((k) => (
          <button key={k} role="tab" aria-selected={tab === k} onClick={() => setTab(k)}>
            {t(`settings.tab.${k}`)}
          </button>
        ))}
      </div>
      {tab === 'claude' && <ClaudeTab />}
      {tab === 'app' && <AppTab onProfilesChanged={onRefresh} />}
      {tab === 'backups' && <BackupsTab home={home} configDir={configDir} onRefresh={onRefresh} onDone={onDone} />}
    </Dialog>
  );
}
