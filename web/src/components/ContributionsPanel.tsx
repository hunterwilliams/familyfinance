import { useEffect, useState } from 'react';
import {
  api,
  formatTHB,
  thbToSatang,
  type Account,
  type ContributionReport,
  type Member,
} from '../api';
import { bangkokMonth, parseMonthInput, shiftMonth } from '../dates';

interface Props {
  members: Member[];
  accounts: Account[];
}

export default function ContributionsPanel({ members, accounts }: Props) {
  const safeMembers = members ?? [];
  const checking = accounts.find((a) => a.type === 'joint_checking');
  const memberMap = Object.fromEntries(safeMembers.map((m) => [m.id, m.name]));

  const [month, setMonth] = useState(() => bangkokMonth());
  const [report, setReport] = useState<ContributionReport | null>(null);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const [defaultTHB, setDefaultTHB] = useState('');
  const [startMonth, setStartMonth] = useState('');
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const [form, setForm] = useState({
    member_id: '',
    amount_thb: '',
    kind: 'cash',
    note: '',
  });

  const load = async (m = month) => {
    const r = await api.getContributionReport(m);
    setError('');
    setReport(r);
    setDefaultTHB(String(r.default_monthly_contribution_satang / 100));
    setStartMonth(r.start_month || '');
    const next: Record<string, string> = {};
    for (const row of r.members ?? []) {
      next[row.member_id] = String(row.desired_satang / 100);
    }
    setDrafts(next);
  };

  useEffect(() => {
    load().catch((e) => setError(e instanceof Error ? e.message : 'Failed to load'));
  }, [month]);

  const saveDefaults = async () => {
    setError('');
    setMessage('');
    const thb = parseFloat(defaultTHB);
    if (Number.isNaN(thb) || thb < 0) {
      setError('Enter a default amount per member');
      return;
    }
    try {
      await api.patchContributionSettings({
        default_monthly_contribution_satang: thbToSatang(thb),
        ...(startMonth ? { start_month: startMonth } : {}),
      });
      setMessage('Household default saved. Months with their own amount are unchanged.');
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed');
    }
  };

  const saveMonthDesired = async (memberId: string) => {
    const thb = parseFloat(drafts[memberId] ?? '');
    if (Number.isNaN(thb) || thb < 0) return;
    setError('');
    try {
      await api.putContributionTarget({
        member_id: memberId,
        contribution_month: month,
        amount_satang: thbToSatang(thb),
      });
      setMessage(`Saved ${month} amount`);
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed');
    }
  };

  const resetMonthDesired = async (memberId: string) => {
    setError('');
    try {
      await api.putContributionTarget({
        member_id: memberId,
        contribution_month: month,
        amount_satang: null,
      });
      setMessage(`Reverted ${month} to household default`);
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed');
    }
  };

  const recordLine = async () => {
    setError('');
    setMessage('');
    const thb = parseFloat(form.amount_thb);
    if (!form.member_id || Number.isNaN(thb) || thb <= 0) return;
    try {
      await api.createContribution({
        member_id: form.member_id,
        amount_satang: thbToSatang(thb),
        contribution_month: month,
        kind: form.kind,
        note: form.note || undefined,
      });
      setForm({ ...form, amount_thb: '', note: '' });
      setMessage(form.kind === 'debt' ? 'Paid via debt recorded' : 'Cash contribution recorded');
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed');
    }
  };

  const removeLine = async (id: string) => {
    if (!window.confirm('Delete this contribution line?')) return;
    setError('');
    try {
      await api.deleteContribution(id);
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed');
    }
  };

  const totals = (report?.members ?? []).reduce(
    (acc, m) => ({
      desired: acc.desired + m.desired_satang,
      cash: acc.cash + m.cash_satang,
      debt: acc.debt + m.debt_satang,
      outstanding: acc.outstanding + m.outstanding_satang,
    }),
    { desired: 0, cash: 0, debt: 0, outstanding: 0 },
  );

  return (
    <div className="panel">
      <h2>Contributions</h2>
      {error && <p className="error">{error}</p>}
      {message && <p className="success">{message}</p>}
      <p className="muted">
        Desired amounts are per month. Saving a member&apos;s amount locks that month so a later
        household default change does not rewrite it. Extra paid in one month carries to later
        months. Cash and paid-via-debt are a contribution ledger — they do not change the SCB
        balance on Balance.
      </p>

      <div className="toolbar">
        <span>Month</span>
        <button type="button" className="secondary" onClick={() => setMonth(shiftMonth(month, -1))}>
          Prev
        </button>
        <input
          type="month"
          min="2000-01"
          max="2100-12"
          value={month}
          onChange={(e) => {
            const next = parseMonthInput(e.target.value);
            if (next) setMonth(next);
          }}
        />
        <button type="button" className="secondary" onClick={() => setMonth(shiftMonth(month, 1))}>
          Next
        </button>
      </div>

      <h3>Household default</h3>
      <p className="muted">Applies only to months without their own saved amount.</p>
      <div className="form-col" style={{ maxWidth: 'none', marginBottom: '1.25rem' }}>
        <div className="toolbar" style={{ marginBottom: 0 }}>
          <label>
            Start tracking{' '}
            <input
              type="month"
              value={startMonth}
              onChange={(e) => {
                if (e.target.value === '') {
                  setStartMonth('');
                  return;
                }
                const next = parseMonthInput(e.target.value);
                if (next) setStartMonth(next);
              }}
            />
          </label>
          <label>
            Default per member (THB){' '}
            <input
              type="number"
              min="0"
              step="1"
              value={defaultTHB}
              onChange={(e) => setDefaultTHB(e.target.value)}
            />
          </label>
          <button type="button" onClick={saveDefaults} disabled={defaultTHB === ''}>
            Save default
          </button>
        </div>
      </div>

      {totals && report && (
        <>
          <h3>This month</h3>
          <div className="stat-grid" style={{ marginBottom: '1rem' }}>
            <div className="stat-card">
              <div className="label">Household target</div>
              <div className="value">{formatTHB(totals.desired)}</div>
            </div>
            <div className="stat-card">
              <div className="label">Cash in</div>
              <div className="value">{formatTHB(totals.cash)}</div>
            </div>
            <div className="stat-card">
              <div className="label">Paid via debt</div>
              <div className="value">{formatTHB(totals.debt)}</div>
            </div>
            <div className="stat-card">
              <div className="label">Outstanding</div>
              <div className="value">{formatTHB(totals.outstanding)}</div>
            </div>
          </div>
          <h3>Overall</h3>
          <div className="stat-grid" style={{ marginBottom: '1.5rem' }}>
            <div className="stat-card">
              <div className="label">Target</div>
              <div className="value">{formatTHB(report.overall_desired)}</div>
            </div>
            <div className="stat-card">
              <div className="label">Cash in</div>
              <div className="value">{formatTHB(report.overall_cash)}</div>
            </div>
            <div className="stat-card">
              <div className="label">Paid via debt</div>
              <div className="value">{formatTHB(report.overall_debt)}</div>
            </div>
            <div className="stat-card">
              <div className="label">Outstanding</div>
              <div className="value">{formatTHB(report.overall_outstanding)}</div>
            </div>
          </div>
        </>
      )}

      {report && (
        <>
          <h3>Per member — {month}</h3>
          <table className="contrib-table">
            <thead>
              <tr>
                <th>Member</th>
                <th>Desired this month</th>
                <th>Cash</th>
                <th>Via debt</th>
                <th>Remaining</th>
              </tr>
            </thead>
            <tbody>
              {(report.members ?? []).map((row) => (
                <tr key={row.member_id}>
                  <td>
                    {memberMap[row.member_id] || row.member_id}
                    {row.uses_month_target ? (
                      <div className="muted">Locked for {month}</div>
                    ) : (
                      <div className="muted">Using household default</div>
                    )}
                    <div className="muted">Overall outstanding {formatTHB(row.overall_outstanding)}</div>
                  </td>
                  <td>
                    <div className="toolbar" style={{ marginBottom: 0 }}>
                      <input
                        type="number"
                        min="0"
                        step="1"
                        value={drafts[row.member_id] ?? ''}
                        onChange={(e) => setDrafts({ ...drafts, [row.member_id]: e.target.value })}
                      />
                      <button type="button" onClick={() => saveMonthDesired(row.member_id)}>
                        Save
                      </button>
                      {row.uses_month_target && (
                        <button type="button" className="secondary" onClick={() => resetMonthDesired(row.member_id)}>
                          Use default
                        </button>
                      )}
                    </div>
                  </td>
                  <td>{formatTHB(row.cash_satang)}</td>
                  <td>{formatTHB(row.debt_satang)}</td>
                  <td>
                    {formatTHB(row.outstanding_satang)}
                    {row.applied_credit_satang > 0 && (
                      <div className="muted">Includes {formatTHB(row.applied_credit_satang)} from earlier months</div>
                    )}
                    {row.overpaid_satang > 0 && (
                      <div className="muted">{formatTHB(row.overpaid_satang)} carries to later months</div>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>

          <h3>Record contribution for {month}</h3>
          <div className="toolbar">
            <select
              value={form.member_id}
              onChange={(e) => setForm({ ...form, member_id: e.target.value })}
            >
              <option value="">Member</option>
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
            <select
              value={form.kind}
              onChange={(e) => setForm({ ...form, kind: e.target.value })}
            >
              <option value="cash">Cash</option>
              <option value="debt">Paid via debt</option>
            </select>
            <input
              placeholder="Note (optional)"
              value={form.note}
              onChange={(e) => setForm({ ...form, note: e.target.value })}
            />
            <button
              type="button"
              onClick={recordLine}
              disabled={!form.member_id || !form.amount_thb || (form.kind === 'cash' && !checking)}
            >
              Record
            </button>
          </div>
          {form.kind === 'cash' && !checking && (
            <p className="muted">No family checking account configured for cash deposits.</p>
          )}

          <h3>{month} line items</h3>
          {(report.lines ?? []).length === 0 ? (
            <p className="muted">No contributions recorded this month.</p>
          ) : (
            <ul className="debt-list">
              {(report.lines ?? []).map((line) => (
                <li key={line.id} style={{ display: 'flex', justifyContent: 'space-between', gap: '0.75rem' }}>
                  <span>
                    <strong>{memberMap[line.member_id] || line.member_id}</strong>
                    {' · '}
                    {line.kind === 'debt' ? 'Paid via debt' : 'Cash'}
                    {' · '}
                    {formatTHB(line.amount_satang)}
                    {line.note ? ` · ${line.note}` : ''}
                  </span>
                  <button type="button" className="secondary" onClick={() => removeLine(line.id)}>
                    Delete
                  </button>
                </li>
              ))}
            </ul>
          )}

          <h3>Month breakdown</h3>
          {(report.history ?? []).length === 0 ? (
            <p className="muted">Set a default and start month to see history.</p>
          ) : (
            <table className="contrib-table">
              <thead>
                <tr>
                  <th>Month</th>
                  <th>Target</th>
                  <th>Cash</th>
                  <th>Via debt</th>
                  <th>Remaining</th>
                </tr>
              </thead>
              <tbody>
                {(report.history ?? []).map((h) => (
                  <tr
                    key={h.month}
                    className={h.month === month ? 'contrib-row-active' : undefined}
                    onClick={() => {
                      const next = parseMonthInput(h.month);
                      if (next) setMonth(next);
                    }}
                    style={{ cursor: 'pointer' }}
                  >
                    <td>{h.month}</td>
                    <td>{formatTHB(h.desired_satang)}</td>
                    <td>{formatTHB(h.cash_satang)}</td>
                    <td>{formatTHB(h.debt_satang)}</td>
                    <td>{formatTHB(h.outstanding_satang)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </>
      )}
    </div>
  );
}
