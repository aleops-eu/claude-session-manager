import { useEffect, useState } from 'react';
import { List } from './api';
import { useT } from './i18n';

export default function App() {
  const t = useT();
  const [count, setCount] = useState<number | null>(null);

  useEffect(() => {
    List().then((r) => setCount(r.rows?.length ?? 0));
  }, []);

  return (
    <div style={{ padding: 16 }}>
      <h1>{t('app.title')}</h1>
      <p>{count === null ? t('app.loading') : t('app.sessionCount', { count })}</p>
    </div>
  );
}
