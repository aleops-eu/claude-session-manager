import { useEffect, useState } from 'react';
import { useT } from '../i18n';
import ProfileSwitcher from '../profiles/ProfileSwitcher';
import type { Filter } from './model';

interface Props {
  query: string;
  onQuery: (q: string) => void;
  filter: Filter;
  onFilter: (f: Filter) => void;
  counts: { all: number; missing: number; running: number };
  onRefresh: () => void;
  onSettings: () => void;
  onManageProfiles: () => void;
  onProfileSwitched: () => void;
  onError: (message: string) => void;
  profilesKey?: unknown;
}

export default function Toolbar({ query, onQuery, filter, onFilter, counts, onRefresh, onSettings, onManageProfiles, onProfileSwitched, onError, profilesKey }: Props) {
  const t = useT();
  const [text, setText] = useState(query);

  // Debounce typing by 150 ms before filtering.
  useEffect(() => {
    if (text === query) return;
    const id = setTimeout(() => onQuery(text), 150);
    return () => clearTimeout(id);
  }, [text, query, onQuery]);

  const chip = (f: Filter, label: string, n: number) => (
    <button className={`chip${filter === f ? ' on' : ''}`} aria-pressed={filter === f} onClick={() => onFilter(f)}>
      {label} {n}
    </button>
  );

  return (
    <div className="bar">
      <ProfileSwitcher reloadKey={profilesKey} onSwitched={onProfileSwitched} onManage={onManageProfiles} onError={onError} />
      <input
        type="search"
        value={text}
        placeholder={t('toolbar.search')}
        aria-label={t('toolbar.search')}
        onChange={(e) => setText(e.target.value)}
      />
      {chip('all', t('toolbar.all'), counts.all)}
      {chip('missing', t('toolbar.missing'), counts.missing)}
      {chip('running', t('toolbar.running'), counts.running)}
      <span className="grow" />
      <button className="btn" onClick={onRefresh}>
        {t('toolbar.refresh')}
      </button>
      <button className="btn" onClick={onSettings}>
        ⚙ {t('toolbar.settings')}
      </button>
    </div>
  );
}
