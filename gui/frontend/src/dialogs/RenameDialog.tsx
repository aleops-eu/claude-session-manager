import { useState } from 'react';
import * as api from '../api';
import { useT } from '../i18n';
import Dialog, { errText, useApply, type Applied } from './Dialog';

interface Props {
  id: string;
  currentName: string;
  onCancel: () => void;
  onDone: (r: Applied) => void;
  onRefresh: () => void;
}

export default function RenameDialog({ id, currentName, onCancel, onDone, onRefresh }: Props) {
  const t = useT();
  const [name, setName] = useState(currentName);
  const [planError, setPlanError] = useState('');
  const { busy, error, run } = useApply();
  const empty = name.trim() === '';

  const confirm = async () => {
    if (empty || busy) return;
    setPlanError('');
    let plan: api.uiapi.PlanDTO;
    try {
      plan = await api.PlanRename(id, name.trim());
    } catch (e) {
      setPlanError(errText(e));
      return;
    }
    const res = await run({ planId: plan.id, name: name.trim(), consented: (plan.affected ?? []).map((a) => a.id) });
    if (res) onDone(res);
    else onRefresh();
  };

  return (
    <Dialog
      title={t('rename.title')}
      onCancel={onCancel}
      buttons={
        <>
          <button className="b" onClick={onCancel}>
            {t('dlg.cancel')}
          </button>
          <button className="b pri" disabled={empty || busy} onClick={confirm}>
            {t('rename.confirm')}
          </button>
        </>
      }
    >
      <input
        className="p"
        autoFocus
        aria-label={t('rename.field')}
        value={name}
        onChange={(e) => setName(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') confirm();
        }}
      />
      {(planError || error) && <div className="warn">{planError || error}</div>}
    </Dialog>
  );
}
