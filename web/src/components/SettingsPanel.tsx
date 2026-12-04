import { useEffect, useState } from 'react';
import { api, type Account, type HouseholdSettings, type Member } from '../api';

interface Props {
  members: Member[];
  accounts: Account[];
  onAccountsChanged: () => void;
  onMembersChanged: () => void;
}

export default function SettingsPanel({ members, accounts, onAccountsChanged, onMembersChanged }: Props) {
  const [s, setS] = useState<HouseholdSettings | null>(null);
  const [openai, setOpenai] = useState('');
  const [model, setModel] = useState('gpt-4o');
  const [lineSecret, setLineSecret] = useState('');
  const [lineToken, setLineToken] = useState('');
  const [msg, setMsg] = useState('');
  const [error, setError] = useState('');
  const [pmMember, setPmMember] = useState('');
  const [pmName, setPmName] = useState('');
  const [pmInstitution, setPmInstitution] = useState('');
  const [memberDrafts, setMemberDrafts] = useState<Record<string, { name: string; name_th: string; default_paid_from: string }>>({});

  useEffect(() => {
    api.getSettings().then((v) => {
      setS(v);
      setModel(v.openai_model || 'gpt-4o');
    }).catch((e) => setError(e.message));
  }, []);

  useEffect(() => {
    if (members[0] && !pmMember) setPmMember(members[0].id);
  }, [members, pmMember]);

  useEffect(() => {
    const next: Record<string, { name: string; name_th: string; default_paid_from: string }> = {};
    for (const m of members) {
      next[m.id] = {
        name: m.name,
        name_th: m.name_th || '',
        default_paid_from: m.default_paid_from === 'family_checking' ? 'family_checking' : 'personal',
      };
    }
    setMemberDrafts(next);
  }, [members]);

  const saveModel = async () => {
    setError('');
    setMsg('');
    try {
      const next = await api.patchSettings({ openai_model: model.trim() || 'gpt-4o' });
      setS(next);
      setMsg('Model saved (API key unchanged)');
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed');
    }
  };

  const saveLine = async () => {
    setError('');
    setMsg('');
    const body: Record<string, string> = {};
    if (lineSecret.trim()) body.line_channel_secret = lineSecret.trim();
    if (lineToken.trim()) body.line_channel_access_token = lineToken.trim();
    if (!Object.keys(body).length) {
      setError('Enter a LINE secret or access token to save');
      return;
    }
    try {
      const next = await api.patchSettings(body);
      setS(next);
      setLineSecret('');
      setLineToken('');
      setMsg('LINE settings saved (API key unchanged)');
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed');
    }
  };

  const saveKey = async () => {
    const key = openai.trim();
    if (!key) return;
    setError('');
    setMsg('');
    try {
      const next = await api.patchSettings({ openai_api_key: key });
      setS(next);
      setOpenai('');
      setMsg('API key saved');
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to save API key');
    }
  };

  const testKey = async () => {
    setError('');
    setMsg('');
    try {
      const body: { openai_api_key?: string; openai_model?: string; check: 'key' } = { check: 'key' };
      if (openai.trim()) body.openai_api_key = openai.trim();
      if (model.trim()) body.openai_model = model.trim();
      const res = await api.testAI(body);
      setMsg(res.message);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'API key test failed');
    }
  };

  const checkModel = async () => {
    setError('');
    setMsg('');
    try {
      const body: { openai_api_key?: string; openai_model?: string; check: 'model' } = { check: 'model' };
      if (openai.trim()) body.openai_api_key = openai.trim();
      if (model.trim()) body.openai_model = model.trim();
      const res = await api.testAI(body);
      setMsg(res.message);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Model check failed');
    }
  };

  const testLine = async () => {
    setError('');
    setMsg('');
    try {
      const body: { line_channel_access_token?: string } = {};
      if (lineToken.trim()) body.line_channel_access_token = lineToken.trim();
      const res = await api.testLine(body);
      setMsg(res.message);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'LINE test failed');
    }
  };

  const saveMembers = async () => {
    setError('');
    try {
      for (const m of members) {
        const d = memberDrafts[m.id];
        if (!d || !d.name.trim()) continue;
        await api.updateMember(m.id, {
          name: d.name.trim(),
          name_th: d.name_th.trim(),
          default_paid_from: d.default_paid_from,
        });
      }
      setMsg('Member names saved');
      onMembersChanged();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to save members');
    }
  };

  const addPaymentMethod = async () => {
    if (!pmMember || !pmName.trim()) return;
    setError('');
    try {
      await api.createAccount({
        name: pmName.trim(),
        type: 'personal',
        member_id: pmMember,
        institution: pmInstitution.trim() || undefined,
      });
      setPmName('');
      setPmInstitution('');
      setMsg('Payment method added');
      onAccountsChanged();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to add payment method');
    }
  };

  const personalMethods = accounts.filter((a) => a.member_id);
  const memberName = (id?: string) => members.find((m) => m.id === id)?.name || 'Unknown';
  const secretStatus = (hasValue: boolean | undefined) => (
    <span className={`secret-status ${hasValue ? 'has-value' : 'no-value'}`}>
      {hasValue ? 'This has a value' : 'No value saved'}
    </span>
  );

  return (
    <div className="panel">
      <h2>Settings</h2>
      {error && <p className="error">{error}</p>}
      {msg && <p className="success">{msg}</p>}

      <h3 style={{ fontSize: '0.95rem', marginTop: '0.5rem' }}>Household members</h3>
      <p className="muted">English and Thai names are used to guess who paid from a receipt. Use the name as it usually appears on slips — not much longer, and not the combined joint-account name.</p>
      <div className="form-col" style={{ maxWidth: 520 }}>
        {members.map((m) => {
          const d = memberDrafts[m.id] || { name: m.name, name_th: m.name_th || '', default_paid_from: 'personal' };
          return (
            <div key={m.id} className="member-names">
              <label>English
                <input
                  value={d.name}
                  onChange={(e) => setMemberDrafts((prev) => ({ ...prev, [m.id]: { ...d, name: e.target.value } }))}
                />
              </label>
              <label>Thai
                <input
                  value={d.name_th}
                  onChange={(e) => setMemberDrafts((prev) => ({ ...prev, [m.id]: { ...d, name_th: e.target.value } }))}
                />
              </label>
              <label>Default pay from
                <select
                  value={d.default_paid_from}
                  onChange={(e) => setMemberDrafts((prev) => ({ ...prev, [m.id]: { ...d, default_paid_from: e.target.value } }))}
                >
                  <option value="family_checking">Family checking</option>
                  <option value="personal">My money</option>
                </select>
              </label>
            </div>
          );
        })}
        <button type="button" onClick={saveMembers}>Save names</button>
      </div>

      <h3 style={{ fontSize: '0.95rem', marginTop: '1.5rem' }}>Payment methods</h3>
      <p className="muted">Optional cards/accounts per person for history. You can log a family expense you paid without picking a method.</p>
      <div className="toolbar">
        <select value={pmMember} onChange={(e) => setPmMember(e.target.value)} aria-label="Member">
          {members.map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}
        </select>
        <input placeholder="Name (e.g. SCB debit)" value={pmName} onChange={(e) => setPmName(e.target.value)} />
        <input placeholder="Bank (optional)" value={pmInstitution} onChange={(e) => setPmInstitution(e.target.value)} />
        <button type="button" onClick={addPaymentMethod} disabled={!pmName.trim() || !pmMember}>Add method</button>
      </div>
      {personalMethods.length > 0 ? (
        <ul className="txn-list" style={{ marginTop: '0.75rem' }}>
          {personalMethods.map((a) => (
            <li key={a.id} className="txn-item">
              <div className="txn-main">
                <div className="txn-top"><span>{memberName(a.member_id)}</span></div>
                <div className="txn-desc">{a.name}</div>
                {a.institution && <div className="txn-meta">{a.institution}</div>}
              </div>
            </li>
          ))}
        </ul>
      ) : (
        <p className="muted">No personal payment methods yet.</p>
      )}

      <h3 style={{ fontSize: '0.95rem', marginTop: '1.5rem' }}>AI</h3>
      {s?.openai_model_fallback && (
        <p className="notice error">No model is saved in Settings or OPENAI_MODEL, so the app fell back to default {s.openai_model}. Save a model below if you already meant to use a specific one.</p>
      )}
      <p className="muted">A key saved here is used instead of environment variables. OpenRouter keys start with sk-or-, OpenAI with sk-, xAI with xai-. Saving the model does not change the API key. Empty model uses the default (gpt-4o, or openai/gpt-4o on OpenRouter).</p>
      <div className="form-col">
        <label>Model
          <input value={model} onChange={(e) => setModel(e.target.value)} placeholder="gpt-4o" />
        </label>
        <div className="btn-row">
          <button type="button" onClick={saveModel}>Save model</button>
          <button type="button" className="secondary" onClick={checkModel}>Check model</button>
        </div>
        <label>AI API key {secretStatus(s?.has_openai_key)}
          <input type="password" placeholder={s?.has_openai_key ? 'Leave blank — current value is kept' : 'sk-or-..., sk-..., or xai-...'} value={openai} onChange={(e) => setOpenai(e.target.value)} autoComplete="off" />
        </label>
        <div className="btn-row">
          <button type="button" onClick={saveKey} disabled={!openai.trim()}>Save API key</button>
          <button type="button" className="secondary" onClick={testKey}>Test API key</button>
        </div>
      </div>

      <h3 style={{ fontSize: '0.95rem', marginTop: '1.5rem' }}>LINE messaging</h3>
      <p className="muted">Used by the bot to reply in LINE. Test checks the access token, friend count when available, and how many people have already messaged the bot.</p>
      <div className="form-col">
        <label>Channel secret {secretStatus(s?.has_line_secret)}
          <input type="password" placeholder={s?.has_line_secret ? 'Leave blank — current value is kept' : 'Channel secret'} value={lineSecret} onChange={(e) => setLineSecret(e.target.value)} autoComplete="off" />
        </label>
        <label>Access token {secretStatus(s?.has_line_token)}
          <input type="password" placeholder={s?.has_line_token ? 'Leave blank — current value is kept' : 'Channel access token'} value={lineToken} onChange={(e) => setLineToken(e.target.value)} autoComplete="off" />
        </label>
        <div className="btn-row">
          <button type="button" onClick={saveLine} disabled={!lineSecret.trim() && !lineToken.trim()}>Save LINE</button>
          <button type="button" className="secondary" onClick={testLine}>Test LINE</button>
        </div>
      </div>
    </div>
  );
}
