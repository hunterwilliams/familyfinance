import { useEffect, useState } from 'react';
import { api, formatTHB, type Account, type Member, type SettlementReport } from '../api';
import { bangkokDate, bangkokMonth, parseMonthInput } from '../dates';

interface Props {
  members: Member[];
  accounts: Account[];
}

export default function SettlementDashboard({ members, accounts }: Props) {
  const safeMembers = members ?? [];
  const checking = accounts.find((a) => a.type === 'joint_checking');
  const [month, setMonth] = useState(() => bangkokMonth());
  const [report, setReport] = useState<SettlementReport | null>(null);
  const [error, setError] = useState('');
  const [payout, setPayout] = useState({
    to_member_id: '',
    amount_thb: '',
    settlement_date: bangkokDate(),
  });
  const [form, setForm] = useState({
    from_member_id: '',
    to_member_id: '',
    amount_thb: '',
    settlement_date: bangkokDate(),
    note: '',
  });
  const [message, setMessage] = useState('');

  const memberMap = Object.fromEntries(safeMembers.map((m) => [m.id, m.name]));

  useEffect(() => {
    api.getSettlementReport(month)
      .then(setReport)
      .catch((e) => setError(e.message));
  }, [month]);

  const recordPayout = async () => {
    if (!checking) return;
    setError('');
    try {
      await api.createSettlement({
        kind: 'household_payout',
        from_account_id: checking.id,
        to_member_id: payout.to_member_id,
        settlement_date: payout.settlement_date,
        amount_satang: Math.round(parseFloat(payout.amount_thb) * 100),
      });
      setMessage('Payout from family checking recorded');
      setReport(await api.getSettlementReport(month));
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed');
    }
  };

  const recordSettlement = async () => {
    setError('');
    try {
      await api.createSettlement({
        kind: 'member_transfer',
        from_member_id: form.from_member_id,
        to_member_id: form.to_member_id,
        settlement_date: form.settlement_date,
        amount_satang: Math.round(parseFloat(form.amount_thb) * 100),
        note: form.note || undefined,
      });
      setMessage('Person-to-person reimbursement recorded');
      setReport(await api.getSettlementReport(month));
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed');
    }
  };

  return (
    <div className="panel">
      <h2>Settlement</h2>
      {error && <p className="error">{error}</p>}
      {message && <p className="success">{message}</p>}

      {report && (
        <>
          <h3 style={{ fontSize: '0.95rem' }}>Outstanding — family checking owes</h3>
          <p className="muted">This is the running IOU until you record a payout from SCB. It does not reset each month.</p>
          {report.family_claims.some((c) => c.outstanding > 0) ? (
            <div className="stat-grid" style={{ marginBottom: '1.5rem' }}>
              {report.family_claims.filter((c) => c.outstanding > 0).map((c) => (
                <div key={c.member_id} className="stat-card">
                  <div className="label">{memberMap[c.member_id] || c.member_id}</div>
                  <div className="value">{formatTHB(c.outstanding)}</div>
                  <div style={{ fontSize: '0.75rem', color: '#6b7280', marginTop: '0.25rem' }}>
                    Fronted {formatTHB(c.paid)} · Paid back {formatTHB(c.repaid)}
                  </div>
                </div>
              ))}
            </div>
          ) : (
            <p style={{ color: '#6b7280' }}>Nothing outstanding. Family checking does not owe anyone.</p>
          )}

          <h3 style={{ marginTop: '1.5rem', fontSize: '0.95rem' }}>Record payout from SCB</h3>
          <div className="toolbar">
            <select
              value={payout.to_member_id}
              onChange={(e) => setPayout({ ...payout, to_member_id: e.target.value })}
            >
              <option value="">Pay to</option>
              {safeMembers.map((m) => (
                <option key={m.id} value={m.id}>{m.name}</option>
              ))}
            </select>
            <input
              type="number"
              placeholder="Amount THB"
              value={payout.amount_thb}
              onChange={(e) => setPayout({ ...payout, amount_thb: e.target.value })}
            />
            <input
              type="date"
              value={payout.settlement_date}
              onChange={(e) => setPayout({ ...payout, settlement_date: e.target.value })}
            />
            <button
              type="button"
              onClick={recordPayout}
              disabled={!checking || !payout.to_member_id || !payout.amount_thb}
            >
              Record payout
            </button>
          </div>
          {!checking && <p className="muted">No family checking account configured.</p>}

          <h3 style={{ marginTop: '1.5rem', fontSize: '0.95rem' }}>Who owes whom (splits)</h3>
          <div className="toolbar">
            <label>
              Month{' '}
              <input
                type="month"
                value={month}
                onChange={(e) => {
                  const next = parseMonthInput(e.target.value);
                  if (next) setMonth(next);
                }}
              />
            </label>
          </div>
          <div className="stat-grid" style={{ marginBottom: '1.5rem' }}>
            {Object.values(report.positions).map((p) => (
              <div key={p.member_id} className="stat-card">
                <div className="label">{memberMap[p.member_id] || p.member_id}</div>
                <div className="value">{formatTHB(p.net)}</div>
                <div style={{ fontSize: '0.75rem', color: '#6b7280', marginTop: '0.25rem' }}>
                  Paid {formatTHB(p.paid)} · Share {formatTHB(p.fair_share)}
                </div>
              </div>
            ))}
          </div>

          {report.debts.length > 0 ? (
            <ul className="debt-list">
              {report.debts.map((d, i) => (
                <li key={i}>
                  <strong>{memberMap[d.from_member_id]}</strong> owes{' '}
                  <strong>{memberMap[d.to_member_id]}</strong>{' '}
                  {formatTHB(d.amount)}
                </li>
              ))}
            </ul>
          ) : (
            <p style={{ color: '#6b7280' }}>No person-to-person splits this month.</p>
          )}
        </>
      )}

      <h3 style={{ marginTop: '1.5rem', fontSize: '0.95rem' }}>Record person-to-person reimbursement</h3>
      <div className="toolbar">
        <select
          value={form.from_member_id}
          onChange={(e) => setForm({ ...form, from_member_id: e.target.value })}
        >
          <option value="">From (debtor)</option>
          {safeMembers.map((m) => (
            <option key={m.id} value={m.id}>{m.name}</option>
          ))}
        </select>
        <select
          value={form.to_member_id}
          onChange={(e) => setForm({ ...form, to_member_id: e.target.value })}
        >
          <option value="">To (creditor)</option>
          {safeMembers.map((m) => (
            <option key={m.id} value={m.id}>{m.name}</option>
          ))}
        </select>
        <input
          type="number"
          placeholder="Amount THB"
          value={form.amount_thb}
          onChange={(e) => setForm({ ...form, amount_thb: e.target.value })}
        />
        <input
          type="date"
          value={form.settlement_date}
          onChange={(e) => setForm({ ...form, settlement_date: e.target.value })}
        />
        <button
          type="button"
          onClick={recordSettlement}
          disabled={!form.from_member_id || !form.to_member_id || !form.amount_thb}
        >
          Record
        </button>
      </div>
    </div>
  );
}
