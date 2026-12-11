import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowDownLeft,
  ArrowUpRight,
  ChevronRight,
  Download,
  Search,
  Wallet as WalletIcon,
  X,
} from 'lucide-react';
import { CustomerLayout } from '../../components/CustomerLayout';
import { apiFetch, formatNaira, getStoredToken } from '../../lib/api';

export const TransactionsPage: React.FC = () => {
  const [transactions, setTransactions] = useState<any[]>([]);
  const [executions, setExecutions] = useState<any[]>([]);
  const [filterType, setFilterType] = useState<'ALL' | 'WALLET' | 'BENEFICIARY'>('ALL');
  const [search, setSearch] = useState('');
  const [selectedTx, setSelectedTx] = useState<any | null>(null);

  useEffect(() => {
    const load = async () => {
      try {
        const [txRes, exRes] = await Promise.all([
          apiFetch<{ transactions: any[] }>('/api/v1/transactions'),
          apiFetch<{ executions: any[] }>('/api/v1/splits/executions'),
        ]);
        setTransactions(txRes.transactions || []);
        setExecutions(exRes.executions || []);
      } catch {
        // ignore
      }
    };
    void load();
  }, []);

  const downloadCSV = async () => {
    const token = getStoredToken();
    const res = await fetch('/api/v1/exports/transactions.csv', {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    });
    if (!res.ok) return;
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `paysplit-statement-${new Date().toISOString().slice(0, 10)}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const downloadReceiptPDF = async () => {
    const latestExec = executions[0];
    if (!latestExec) return;
    const token = getStoredToken();
    const res = await fetch(`/api/v1/exports/executions/${latestExec.id}/receipt.pdf`, {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    });
    if (!res.ok) return;
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `paysplit-receipt-${latestExec.id.slice(0, 8)}.pdf`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const filtered = transactions.filter((tx) => {
    if (filterType === 'WALLET' && tx.entry_type !== 'WALLET_ALLOCATION') return false;
    if (filterType === 'BENEFICIARY' && tx.entry_type !== 'BENEFICIARY_PAYOUT') return false;
    return `${tx.reference} ${tx.description}`.toLowerCase().includes(search.toLowerCase());
  });

  return (
    <CustomerLayout>
      {/* Header matching Screenshot 10 */}
      <div className="mb-6 flex flex-col justify-between gap-4 sm:flex-row sm:items-center">
        <div>
          <h1 className="text-xl font-bold text-slate-900">Transactions</h1>
          <div className="mt-1 flex items-center gap-1.5 text-xs">
            <Link to="/dashboard" className="font-medium text-[#1D8BF1] hover:underline">
              Dashboard
            </Link>
            <span className="text-slate-400">/</span>
            <span className="text-slate-500">Transactions</span>
          </div>
        </div>

        <button
          type="button"
          onClick={downloadCSV}
          className="inline-flex items-center gap-2 rounded-xl bg-[#1D8BF1] px-4 py-2.5 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC]"
        >
          <Download className="h-4 w-4" />
          <span>Export Statement CSV</span>
        </button>
      </div>

      {/* Transaction & Splits History Card matching Screenshot 10 */}
      <div className="rounded-2xl border border-slate-200/80 bg-white">
        <div className="flex flex-col justify-between gap-3 border-b border-slate-100 px-6 py-4 sm:flex-row sm:items-center">
          <h2 className="text-sm font-semibold text-slate-900">Transaction &amp; Splits History</h2>
          <div className="flex items-center gap-2.5">
            <div className="relative">
              <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
              <input
                type="text"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="Search"
                className="h-8 w-44 rounded-lg border border-slate-200 pr-3 pl-8 text-xs focus:border-[#1D8BF1] focus:outline-none"
              />
            </div>

            <div className="inline-flex rounded-lg border border-slate-200 bg-slate-50 p-0.5 text-[11px]">
              {(['ALL', 'WALLET', 'BENEFICIARY'] as const).map((t) => (
                <button
                  key={t}
                  type="button"
                  onClick={() => setFilterType(t)}
                  className={`rounded-md px-2.5 py-1 font-medium capitalize ${
                    filterType === t ? 'bg-white text-slate-900 shadow-2xs' : 'text-slate-500'
                  }`}
                >
                  {t.toLowerCase()}
                </button>
              ))}
            </div>
          </div>
        </div>

        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead>
              <tr className="border-b border-slate-100 bg-slate-50/60 text-[11px] text-slate-500">
                <th className="py-3.5 pr-4 pl-6">Reference</th>
                <th className="px-4 py-3.5">Destination</th>
                <th className="px-4 py-3.5">Category</th>
                <th className="px-4 py-3.5">Date</th>
                <th className="px-4 py-3.5">Status</th>
                <th className="py-3.5 pr-6 pl-4 text-right">Amount</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {filtered.map((tx) => {
                const isSalaryIn = tx.entry_type === 'SALARY_PAYIN';
                const isWalletMove = tx.entry_type === 'WALLET_ALLOCATION';
                return (
                  <tr
                    key={`${tx.id}-${tx.account_type}-${tx.direction}`}
                    onClick={() => setSelectedTx(tx)}
                    className="cursor-pointer hover:bg-slate-50/80"
                  >
                    <td className="py-3.5 pr-4 pl-6 font-mono text-[11px] text-slate-600">
                      {tx.reference}
                    </td>
                    <td className="px-4 py-3.5">
                      <div className="flex items-center gap-2">
                        {isSalaryIn ? (
                          <ArrowDownLeft className="h-3.5 w-3.5 text-emerald-600" />
                        ) : isWalletMove ? (
                          <WalletIcon className="h-3.5 w-3.5 text-[#1D8BF1]" />
                        ) : (
                          <ArrowUpRight className="h-3.5 w-3.5 text-rose-500" />
                        )}
                        <span className="font-medium text-slate-800">{tx.description}</span>
                      </div>
                    </td>
                    <td className="px-4 py-3.5">
                      <span className="rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 text-[10px] text-slate-600">
                        {tx.entry_type.replace(/_/g, ' ')}
                      </span>
                    </td>
                    <td className="px-4 py-3.5 text-slate-500">
                      {new Date(tx.created_at).toLocaleString('en-US', {
                        month: 'short',
                        day: '2-digit',
                        year: 'numeric',
                        hour: '2-digit',
                        minute: '2-digit',
                      })}
                    </td>
                    <td className="px-4 py-3.5">
                      <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-[10px] font-semibold text-emerald-600">
                        Success
                      </span>
                    </td>
                    <td className="py-3.5 pr-6 pl-4 text-right font-semibold">
                      <div className="inline-flex items-center gap-2">
                        <span
                          className={
                            isSalaryIn
                              ? 'text-emerald-600'
                              : isWalletMove
                                ? 'text-[#1D8BF1]'
                                : 'text-rose-500'
                          }
                        >
                          {isSalaryIn ? '+' : '-'}
                          {formatNaira(tx.amount_kobo)}
                        </span>
                        <ChevronRight className="h-3.5 w-3.5 text-slate-400" />
                      </div>
                    </td>
                  </tr>
                );
              })}
              {filtered.length === 0 && (
                <tr>
                  <td colSpan={6} className="py-10 text-center text-slate-400">
                    No ledger transactions recorded yet.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </div>

      {/* Receipt Slide-Over Modal matching Screenshot 11 */}
      {selectedTx && (
        <div className="fixed inset-0 z-50 flex justify-end bg-slate-900/35 backdrop-blur-xs">
          <div className="flex h-full w-full max-w-md flex-col justify-between bg-white p-6 shadow-2xl">
            <div>
              <div className="flex items-center justify-between border-b border-slate-100 pb-4">
                <h3 className="text-sm font-bold text-slate-900">Transaction Details</h3>
                <button
                  type="button"
                  onClick={() => setSelectedTx(null)}
                  className="text-slate-400 hover:text-slate-700"
                >
                  <X className="h-5 w-5" />
                </button>
              </div>

              <div className="mt-6 rounded-2xl border border-slate-100 bg-slate-50/70 p-6 text-center">
                <p className="text-xs text-slate-500">Total Disbursed Amount</p>
                <p className="mt-1.5 text-3xl font-bold text-slate-900">
                  {formatNaira(selectedTx.amount_kobo)}
                </p>
                <span className="mt-2 inline-block rounded-full bg-emerald-50 px-3 py-0.5 text-[11px] font-semibold text-emerald-600">
                  Success
                </span>
              </div>

              <div className="mt-6 space-y-4 text-xs">
                <div className="flex items-center justify-between border-b border-slate-100 pb-3">
                  <span className="text-slate-500">Recipient / Destination</span>
                  <span className="font-semibold text-slate-900">{selectedTx.description}</span>
                </div>
                <div className="flex items-center justify-between border-b border-slate-100 pb-3">
                  <span className="text-slate-500">Account Ledger</span>
                  <span className="font-semibold text-slate-900">{selectedTx.account_type}</span>
                </div>
                <div className="flex items-center justify-between border-b border-slate-100 pb-3">
                  <span className="text-slate-500">Timestamp</span>
                  <span className="font-semibold text-slate-900">
                    {new Date(selectedTx.created_at).toLocaleString()}
                  </span>
                </div>
                <div className="flex items-center justify-between border-b border-slate-100 pb-3">
                  <span className="text-slate-500">Settlement Reference</span>
                  <span className="font-mono font-semibold text-slate-900">{selectedTx.reference}</span>
                </div>
              </div>
            </div>

            <div className="flex justify-end border-t border-slate-100 pt-4">
              <button
                type="button"
                onClick={downloadReceiptPDF}
                className="inline-flex items-center gap-2 rounded-xl border border-slate-200 px-4 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
              >
                <Download className="h-4 w-4" />
                <span>Export Receipt PDF</span>
              </button>
            </div>
          </div>
        </div>
      )}
    </CustomerLayout>
  );
};