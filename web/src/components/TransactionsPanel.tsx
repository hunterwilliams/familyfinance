import { useCallback, useEffect, useMemo, useState } from 'react';
import TransactionGrid from './TransactionGrid';
import TransactionList from './TransactionList';
import { api, type Account, type AuthUser, type Category, type Member, type Transaction } from '../api';
import { bangkokDate } from '../dates';
import { defaultPaidByKey } from '../paidBy';
import { prepareReceiptImage } from '../receiptImage';

interface Props {
  members: Member[];
  accounts: Account[];
  categories: Category[];
  me: AuthUser | null;
  onAccountsChanged?: () => void;
}

function checkingAccount(accounts: Account[]) {
  return accounts.find((a) => a.type === 'joint_checking');
}
function creditAccount(accounts: Account[]) {
  return accounts.find((a) => a.type === 'joint_credit');
}

export default function TransactionsPanel({ members, accounts, categories, me, onAccountsChanged }: Props) {
  const [view, setView] = useState<'list' | 'grid'>('list');
  const [txns, setTxns] = useState<Transaction[]>([]);
  const [error, setError] = useState('');
  const [desc, setDesc] = useState('');
  const [amount, setAmount] = useState('');
  const [expenseType, setExpenseType] = useState<'family' | 'split'>('family');
  const [paidBy, setPaidBy] = useState(() => defaultPaidByKey(me, members));
  const [accountId, setAccountId] = useState('');
  const [categoryId, setCategoryId] = useState('');
  const [draft, setDraft] = useState<{ merchant?: string; date?: string; amount_satang?: number; paid_by?: string } | null>(null);
  const [parsing, setParsing] = useState(false);
  const [notice, setNotice] = useState<{ tone: 'info' | 'ok' | 'error'; text: string } | null>(null);

  const load = useCallback(async () => {
    try {
      setTxns(await api.getTransactions());
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed');
    }
  }, []);

  useEffect(() => { load(); }, [load]);
  useEffect(() => {
    if (categories[0] && !categoryId) setCategoryId(categories[0].id);
  }, [categories, categoryId]);
  useEffect(() => {
    setPaidBy(defaultPaidByKey(me, members));
  }, [me, members]);

  const familyFunded = paidBy === 'family_checking' || paidBy === 'family_credit';
  const paymentMethods = useMemo(() => {
    if (familyFunded) return [];
    return accounts.filter((a) => a.member_id === paidBy);
  }, [accounts, paidBy, familyFunded]);

  useEffect(() => {
    if (paidBy === 'family_checking') {
      setAccountId(checkingAccount(accounts)?.id || '');
    } else if (paidBy === 'family_credit') {
      setAccountId(creditAccount(accounts)?.id || '');
    } else {
      setAccountId('');
    }
  }, [paidBy, accounts]);

  const add = async () => {
    if (!amount) return;
    const isFamily = expenseType === 'family';
    const memberPaid = !familyFunded;
    if (isFamily && !memberPaid && !accountId) {
      setError('Pick a family account');
      return;
    }
    setError('');
    setNotice(null);
    await api.createTransaction({
      account_id: accountId || null,
      category_id: categoryId || undefined,
      paid_by_member_id: memberPaid ? paidBy : null,
      is_joint: isFamily,
      transaction_date: draft?.date || bangkokDate(),
      description: desc,
      amount_satang: Math.round(parseFloat(amount) * 100),
    });
    setDesc('');
    setAmount('');
    setDraft(null);
    await load();
    onAccountsChanged?.();
  };

  const onFile = async (file: File) => {
    setError('');
    setDraft(null);
    setParsing(true);
    setNotice({ tone: 'info', text: `Preparing photo… (${file.name || 'image'}, ${(file.size / (1024 * 1024)).toFixed(1)} MB)` });
    try {
      const prepared = await prepareReceiptImage(file);
      setNotice({
        tone: 'info',
        text: prepared.note ? `Reading receipt… ${prepared.note}` : 'Reading receipt… this can take a few seconds.',
      });
      const parsed = await api.parseReceipt(prepared.file);
      if (parsed.merchant) setDesc(parsed.merchant);
      if (parsed.amount_satang) setAmount(String(parsed.amount_satang / 100));
      setExpenseType('family');
      let paidByLabel = 'your default';
      if (parsed.paid_from === 'family_checking' || (parsed.is_joint && !parsed.paid_by_member_id && parsed.paid_from !== 'personal')) {
        if (parsed.paid_from === 'family_credit') {
          setPaidBy('family_credit');
          paidByLabel = 'Family · KTC';
        } else {
          setPaidBy('family_checking');
          paidByLabel = 'Family · SCB';
        }
      } else if (parsed.paid_by_member_id) {
        setPaidBy(parsed.paid_by_member_id);
        paidByLabel = members.find((m) => m.id === parsed.paid_by_member_id)?.name || 'member';
      } else if (parsed.paid_from === 'personal') {
        const key = defaultPaidByKey(me, members);
        setPaidBy(key === 'family_checking' ? (me?.member_id || members[0]?.id || key) : key);
        paidByLabel = 'you';
      }
      if (parsed.account_holder) {
        paidByLabel += ` (slip: ${parsed.account_holder})`;
      }
      const summary = `Receipt suggestion loaded${paidByLabel ? ` — ${paidByLabel}` : ''} — review and add.`;
      setDraft({ ...parsed, paid_by: paidByLabel });
      setNotice({ tone: 'ok', text: summary });
    } catch (e) {
      const text = e instanceof Error && e.message ? e.message : 'Could not read that receipt.';
      setNotice({ tone: 'error', text });
    } finally {
      setParsing(false);
    }
  };

  return (
    <div className="panel">
      <div className="toolbar">
        <h2 style={{ margin: 0, flex: 1 }}>Transactions</h2>
        <button type="button" className={view === 'list' ? '' : 'secondary'} onClick={() => setView('list')}>List</button>
        <button type="button" className={view === 'grid' ? '' : 'secondary'} onClick={() => setView('grid')}>Grid</button>
      </div>
      {error && <p className="error">{error}</p>}
      {notice && (
        <p className={`notice ${notice.tone}`} role="status" aria-live="polite">
          {parsing && <span className="spinner" aria-hidden="true" />}
          {notice.text}
        </p>
      )}
      <div className="toolbar">
        <input placeholder="Description" value={desc} onChange={(e) => setDesc(e.target.value)} />
        <input type="number" placeholder="Amount THB" value={amount} onChange={(e) => setAmount(e.target.value)} />
        <select value={expenseType} onChange={(e) => setExpenseType(e.target.value as 'family' | 'split')} aria-label="Expense type">
          <option value="family">Family expense</option>
          <option value="split">Split between us</option>
        </select>
        <select value={paidBy} onChange={(e) => setPaidBy(e.target.value)} aria-label="Who paid">
          <option value="family_checking">Family · SCB</option>
          <option value="family_credit">Family · KTC</option>
          {members.map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}
        </select>
        <select
          value={accountId}
          onChange={(e) => setAccountId(e.target.value)}
          aria-label="Payment method"
        >
          {familyFunded ? (
            paidBy === 'family_checking'
              ? accounts.filter((a) => a.type === 'joint_checking').map((a) => <option key={a.id} value={a.id}>{a.name}</option>)
              : accounts.filter((a) => a.type === 'joint_credit').map((a) => <option key={a.id} value={a.id}>{a.name}</option>)
          ) : (
            <>
              <option value="">Payment method (optional)</option>
              {paymentMethods.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
            </>
          )}
        </select>
        <select value={categoryId} onChange={(e) => setCategoryId(e.target.value)} aria-label="Category">
          {categories.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
        </select>
        <button type="button" onClick={add} disabled={!amount || (familyFunded && !accountId)}>Add</button>
        <label className={`file-btn${parsing ? ' disabled' : ''}`}>
          {parsing ? 'Processing…' : 'Receipt photo'}
          <input
            type="file"
            accept="image/*"
            hidden
            disabled={parsing}
            onChange={(e) => {
              const file = e.target.files?.[0];
              e.target.value = '';
              if (file) onFile(file);
            }}
          />
        </label>
      </div>
      {view === 'list' ? (
        <TransactionList members={members} accounts={accounts} categories={categories} transactions={txns} onChanged={load} />
      ) : (
        <TransactionGrid members={members} accounts={accounts} categories={categories} me={me} />
      )}
    </div>
  );
}
