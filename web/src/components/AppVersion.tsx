import { useEffect, useState } from 'react';
import { api } from '../api';

export default function AppVersion() {
  const [commit, setCommit] = useState('');

  useEffect(() => {
    api.getHealth().then((h) => setCommit(h.commit || '')).catch(() => setCommit(''));
  }, []);

  if (!commit) return null;
  return <span className="app-version" title="Deployed git commit">{commit}</span>;
}
