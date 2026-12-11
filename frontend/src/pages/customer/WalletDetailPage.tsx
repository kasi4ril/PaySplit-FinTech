import React, { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import {
  ArrowLeft,
  ArrowLeftRight,
  ChevronRight,
  RefreshCw,
  X,
} from 'lucide-react';
import { CustomerLayout } from '../../components/CustomerLayout';
import { apiFetch, formatNaira } from '../../lib/api';

export const WalletDetailPage: React.FC = () => {
  const { walletId } = useParams<{ walletId: string }>();
  const [wallet, setWallet] = useState<any>(null);
  const [linkedRule, setLinkedRule] = useState<any>(null);
  const [transactions, setTransactions] = useState<any[]>([]);
  const [showMoveModal, setShowMoveModal] = useState(false);
  const [moveNaira, setMoveNaira] = useState('');
  const [moving, setMoving] = useState(false);
  const [feedback, setFeedback] = useState<string | null>(null);

  const load = async () => {
    try {
      const [wRes, rRes, txRes] = await Promise.all([
        apiFetch<{ wallets: any[] }>('/api/v1/wallets'),
        apiFetch<{ rules: any[] }>('/api/v1/split-rules'),
        apiFetch<{ transactions: any[] }>('/api/v1/transactions'),
      ]);
      const found = wRes.wallets?.find((w) => w.id === walletId);
      setWallet(found || null);
      const rule = rRes.rules?.find((r) => r.wallet_id === walletId);
      setLinkedRule(rule || null);
      setTransactions(
        (txRes.transactions || []).filter((t) => t.account_type === 'SAVINGS_WALLET')
      );
    } catch {
      // ignore
    }
  };

  useEffect(() => {
    void load();
  }, [walletId]);

  const handleMoveToSalary = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!walletId) return;
    setMoving(true);
    setFeedback(null);
    try {
      const amount_kobo = Math.round(parseFloat(moveNaira) * 100);
      await apiFetch(`/api/v1/wallets/${walletId}/move-to-salary`, {
        method: 'POST',
        body: JSON.stringify({ amount_kobo }),
      });
      setFeedback(`Moved ${formatNaira(amount_kobo)} back to your Salary Collection Account.`);
      setShowMoveModal(false);
      setMoveNaira('');
      await load();
    } catch (err: any) {
      setFeedback(err?.message || 'Transfer failed');
    } finally {
      setMoving(false);
    }
  };

  const balKobo = wallet?.balance_kobo ?? 0;
  const targetKobo = wallet?.target_kobo ?? 100000000;
  const pct = Math.min(100, Math.round((balKobo / targetKobo) * 100));

  return (
    <CustomerLayout>
      {/* Breadcrumb matching Screenshot 20 */}
      <div className="mb-6">
        <h1 className="text-xl font-bold text-slate-900">Destinations</h1>
        <div className="mt-1 flex items-center gap-1.5 text-xs">
          <Link to="/dashboard" className="font-medium text-[#1D8BF1] hover:underline">
            Dashboard
          </Link>
          <span className="text-slate-400">/</span>
          <Link to="/destinations" className="font-medium text-[#1D8BF1] hover:underline">
            Destinations
          </Link>
          <span className="text-slate-400">/</span>
          <span className="text-slate-500">{wallet?.name || 'Wallet'}</span>
        </div>
      </div>

      {feedback && (
        <div className="mb-5 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-xs font-medium text-emerald-800">
          {feedback}
        </div>
      )}

      <div className="rounded-2xl border border-slate-200/80 bg-white p-6">
        {/* Title Row with "Move" CTA matching Screenshot 20 */}
        <div className="mb-6 flex items-center justify-between">
          <Link
            to="/destinations"
            className="inline-flex items-center gap-2 text-base font-bold text-slate-900 hover:text-[#1D8BF1]"
          >
            <ArrowLeft className="h-4 w-4" />
            <span>{wallet?.name || 'Savings Wallet'}</span>
          </Link>

          <button
            type="button"
            onClick={() => setShowMoveModal(true)}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[#1D8BF1] px-4 py-2 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC]"
          >
            <ArrowLeftRight className="h-3.5 w-3.5" />
            <span>Move to Salary</span>
          </button>
        </div>

        {/* 4 Ice-Blue Metric Cards matching Screenshot 20 */}
        <div className="mb-6 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <div className="rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-5">
            <div className="flex items-center justify-between text-xs font-medium text-slate-600">
              <span>Available Balance</span>
              <ChevronRight className="h-4 w-4 text-slate-400" />
            </div>
            <p className="mt-3 text-2xl font-bold text-slate-900">{formatNaira(balKobo)}</p>
            <p className="mt-1 text-[11px] text-slate-500">Available in wallet</p>
          </div>

          <div className="rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-5">
            <div className="flex items-center justify-between text-xs font-medium text-slate-600">
              <span>Category</span>
              <ChevronRight className="h-4 w-4 text-slate-400" />
            </div>
            <p className="mt-3 text-xl font-bold text-slate-900">{wallet?.category || 'Savings'}</p>
            <p className="mt-1 text-[11px] text-slate-500">Purpose bucket</p>
          </div>

          <div className="rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-5">
            <div className="flex items-center justify-between text-xs font-medium text-slate-600">
              <span>Target Goal</span>
              <ChevronRight className="h-4 w-4 text-slate-400" />
            </div>
            <p className="mt-3 text-2xl font-bold text-slate-900">
              {wallet?.target_kobo ? formatNaira(wallet.target_kobo) : 'Open Goal'}
            </p>
            <p className="mt-1 text-[11px] text-slate-500">Savings milestone</p>
          </div>

          <div className="rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-5">
            <div className="flex items-center justify-between text-xs font-medium text-slate-600">
              <span>Goal Progress Target</span>
            </div>
            <div className="mt-3 flex justify-between text-[11px]">
              <span className="text-slate-500">Completion</span>
              <span className="font-bold text-slate-900">{pct}%</span>
            </div>
            <div className="mt-2 h-2.5 w-full rounded-full bg-slate-200">
              <div className="h-2.5 rounded-full bg-slate-900" style={{ width: `${pct}%` }} />
            </div>
          </div>
        </div>

        {/* Linked Rule Card */}
        <div className="mb-6 rounded-2xl border border-slate-200/80 p-5">
          <p className="mb-3 text-xs font-semibold text-slate-800">Linked Rule</p>
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div>
              <p className="text-[11px] text-slate-400">Allocation Method/Value</p>
              <p className="mt-0.5 text-base font-bold text-slate-900">
                {linkedRule
                  ? linkedRule.allocation_type === 'FIXED'
                    ? formatNaira(linkedRule.allocation_value)
                    : `${(linkedRule.allocation_value / 100).toFixed(1)}%`
                  : 'No split rule linked yet'}
              </p>
            </div>
            <Link
              to="/split-rules"
              className="inline-flex items-center gap-1.5 rounded-xl border border-sky-200 bg-sky-50/50 px-3.5 py-2 text-xs font-semibold text-[#1D8BF1] hover:bg-sky-100/60"
            >
              <RefreshCw className="h-3.5 w-3.5" />
              <span>Reconfigure Rule</span>
            </Link>
          </div>
        </div>

        {/* Wallet Transaction History */}
        <div>
          <h3 className="mb-3 text-sm font-semibold text-slate-900">Wallet Transaction History</h3>
          <div className="overflow-x-auto rounded-xl border border-slate-100">
            <table className="w-full text-left text-xs">
              <thead>
                <tr className="border-b border-slate-100 bg-slate-50/60 text-[11px] text-slate-500">
                  <th className="py-3 pr-4 pl-4">Reference</th>
                  <th className="px-4 py-3">Description</th>
                  <th className="px-4 py-3">Date</th>
                  <th className="py-3 pr-4 pl-4 text-right">Amount</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {transactions.map((t) => (
                  <tr key={`${t.id}-${t.direction}`}>
                    <td className="py-3 pr-4 pl-4 font-mono text-[11px] text-slate-600">
                      {t.reference}
                    </td>
                    <td className="px-4 py-3 text-slate-800">{t.description}</td>
                    <td className="px-4 py-3 text-slate-500">
                      {new Date(t.created_at).toLocaleDateString()}
                    </td>
                    <td className="py-3 pr-4 pl-4 text-right font-semibold text-[#1D8BF1]">
                      {t.direction === 'CREDIT' ? '+' : '-'}
                      {formatNaira(t.amount_kobo)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      </div>

      {/* Move Wallet Balance Back to Salary Collection Account Modal (FR-11) */}
      {showMoveModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4 backdrop-blur-xs">
          <div className="w-full max-w-md rounded-2xl bg-white p-6 shadow-2xl">
            <div className="flex items-center justify-between">
              <h3 className="text-base font-bold text-slate-900">
                Move Funds to Salary Account
              </h3>
              <button
                type="button"
                onClick={() => setShowMoveModal(false)}
                className="text-slate-400 hover:text-slate-700"
              >
                <X className="h-5 w-5" />
              </button>
            </div>
            <p className="mt-1 text-xs text-slate-500">
              Available in {wallet?.name}:{' '}
              <span className="font-bold text-slate-900">{formatNaira(balKobo)}</span>
            </p>

            <form onSubmit={handleMoveToSalary} className="mt-4 space-y-4">
              <div>
                <label className="block text-xs font-medium text-slate-700">Amount (NGN)</label>
                <input
                  type="number"
                  step="any"
                  min="1"
                  max={balKobo / 100}
                  required
                  value={moveNaira}
                  onChange={(e) => setMoveNaira(e.target.value)}
                  placeholder="e.g. 50000"
                  className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-sm font-semibold focus:border-[#1D8BF1] focus:outline-none"
                />
              </div>

              <div className="flex justify-end gap-2.5 pt-2">
                <button
                  type="button"
                  onClick={() => setShowMoveModal(false)}
                  className="rounded-xl border border-slate-200 px-4 py-2 text-xs font-semibold text-slate-600"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={moving}
                  className="rounded-xl bg-[#1D8BF1] px-5 py-2 text-xs font-semibold text-white hover:bg-[#1674CC] disabled:opacity-50"
                >
                  {moving ? 'Moving...' : 'Confirm Move'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </CustomerLayout>
  );
};