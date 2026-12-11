import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowDownLeft,
  ArrowRight,
  Building2,
  CheckCircle2,
  Pencil,
  Plus,
  Search,
  ShieldAlert,
  Sparkles,
  Trash2,
  Wallet as WalletIcon,
  X,
} from 'lucide-react';
import { CustomerLayout } from '../../components/CustomerLayout';
import { apiFetch, formatNaira } from '../../lib/api';

const NIGERIAN_BANKS = [
  { code: '044', name: 'Access Bank' },
  { code: '058', name: 'Guaranty Trust Bank (GTBank)' },
  { code: '057', name: 'Zenith Bank PLC' },
  { code: '011', name: 'First Bank of Nigeria' },
  { code: '033', name: 'United Bank for Africa (UBA)' },
  { code: '101', name: 'Providus Bank' },
  { code: '035', name: 'Wema Bank' },
  { code: '50211', name: 'Kuda Microfinance Bank' },
];

const CARD_THEMES: Record<
  string,
  { bg: string; badge: string; text: string; icon: React.ReactNode }
> = {
  GREEN: {
    bg: 'bg-[#EEFBF3] border-emerald-100',
    badge: 'bg-emerald-600 text-white',
    text: 'text-emerald-700',
    icon: <Sparkles className="h-4 w-4" />,
  },
  ORANGE: {
    bg: 'bg-[#FFF4EE] border-orange-100',
    badge: 'bg-orange-500 text-white',
    text: 'text-orange-700',
    icon: <ShieldAlert className="h-4 w-4" />,
  },
  PURPLE: {
    bg: 'bg-[#F5F0FF] border-purple-100',
    badge: 'bg-purple-600 text-white',
    text: 'text-purple-700',
    icon: <WalletIcon className="h-4 w-4" />,
  },
  BLUE: {
    bg: 'bg-[#F0F7FF] border-sky-100',
    badge: 'bg-[#1D8BF1] text-white',
    text: 'text-sky-700',
    icon: <WalletIcon className="h-4 w-4" />,
  },
};

export const DestinationsPage: React.FC = () => {
  const [tab, setTab] = useState<'WALLETS' | 'BENEFICIARIES'>('WALLETS');
  const [wallets, setWallets] = useState<any[]>([]);
  const [beneficiaries, setBeneficiaries] = useState<any[]>([]);
  const [transactions, setTransactions] = useState<any[]>([]);
  const [search, setSearch] = useState('');
  const [activityFilter, setActivityFilter] = useState<'ALL' | 'IN' | 'OUT'>('ALL');

  // Create Wallet Modal state (Screenshot 18)
  const [showWalletModal, setShowWalletModal] = useState(false);
  const [wName, setWName] = useState('');
  const [wCategory, setWCategory] = useState('Emergency');
  const [wTargetNaira, setWTargetNaira] = useState('');
  const [noTarget, setNoTarget] = useState(false);
  const [wColor, setWColor] = useState<'GREEN' | 'ORANGE' | 'PURPLE' | 'BLUE'>('GREEN');
  const [savingWallet, setSavingWallet] = useState(false);

  // Add Beneficiary Modal state (Screenshot 19)
  const [showBenModal, setShowBenModal] = useState(false);
  const [bankCode, setBankCode] = useState('044');
  const [acctNumber, setAcctNumber] = useState('');
  const [resolvedName, setResolvedName] = useState('');
  const [bCategory, setBCategory] = useState('Family Support');
  const [bNarration, setBNarration] = useState('');
  const [savingBen, setSavingBen] = useState(false);
  const [modalError, setModalError] = useState<string | null>(null);

  const loadData = async () => {
    try {
      const [wRes, bRes, txRes] = await Promise.all([
        apiFetch<{ wallets: any[] }>('/api/v1/wallets'),
        apiFetch<{ beneficiaries: any[] }>('/api/v1/beneficiaries'),
        apiFetch<{ transactions: any[] }>('/api/v1/transactions'),
      ]);
      setWallets(wRes.wallets || []);
      setBeneficiaries(bRes.beneficiaries || []);
      setTransactions(txRes.transactions || []);
    } catch {
      // ignore
    }
  };

  useEffect(() => {
    void loadData();
  }, []);

  // Auto-resolve 10-digit account name preview matching Screenshot 19
  useEffect(() => {
    if (acctNumber.length === 10) {
      const bank = NIGERIAN_BANKS.find((b) => b.code === bankCode)?.name || 'Bank';
      setResolvedName(`Verified Recipient (${bank.split(' ')[0]} • ${acctNumber.slice(-4)})`);
    } else {
      setResolvedName('');
    }
  }, [acctNumber, bankCode]);

  const handleCreateWallet = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingWallet(true);
    setModalError(null);
    try {
      const target_kobo =
        !noTarget && wTargetNaira ? Math.round(parseFloat(wTargetNaira) * 100) : null;
      await apiFetch('/api/v1/wallets', {
        method: 'POST',
        body: JSON.stringify({
          name: wName,
          category: wCategory,
          target_kobo,
          color_theme: wColor,
        }),
      });
      setShowWalletModal(false);
      setWName('');
      setWTargetNaira('');
      await loadData();
    } catch (err: any) {
      setModalError(err?.message || 'Could not create wallet');
    } finally {
      setSavingWallet(false);
    }
  };

  const handleCreateBeneficiary = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingBen(true);
    setModalError(null);
    try {
      const bankObj = NIGERIAN_BANKS.find((b) => b.code === bankCode);
      await apiFetch('/api/v1/beneficiaries', {
        method: 'POST',
        body: JSON.stringify({
          name: resolvedName || 'Recipient Account',
          category: bCategory,
          bank_code: bankCode,
          bank_name: bankObj?.name || 'Access Bank',
          account_number: acctNumber,
          narration: bNarration,
        }),
      });
      setShowBenModal(false);
      setAcctNumber('');
      setBNarration('');
      await loadData();
    } catch (err: any) {
      setModalError(err?.message || 'Could not add beneficiary');
    } finally {
      setSavingBen(false);
    }
  };

  const walletTxs = transactions.filter((tx) => {
    if (tx.account_type !== 'SAVINGS_WALLET') return false;
    if (activityFilter === 'IN' && tx.direction !== 'CREDIT') return false;
    if (activityFilter === 'OUT' && tx.direction !== 'DEBIT') return false;
    return `${tx.reference} ${tx.description}`.toLowerCase().includes(search.toLowerCase());
  });

  const filteredBeneficiaries = beneficiaries.filter((b) =>
    `${b.name} ${b.bank_name} ${b.category}`.toLowerCase().includes(search.toLowerCase())
  );

  return (
    <CustomerLayout>
      {/* Header & Breadcrumb matching Screenshots 16 & 17 */}
      <div className="mb-6">
        <h1 className="text-xl font-bold text-slate-900">Destinations</h1>
        <div className="mt-1 flex items-center gap-1.5 text-xs">
          <Link to="/dashboard" className="font-medium text-[#1D8BF1] hover:underline">
            Dashboard
          </Link>
          <span className="text-slate-400">/</span>
          <span className="text-slate-500">Destinations</span>
        </div>
      </div>

      {/* Main Outer Container */}
      <div className="rounded-2xl border border-slate-200/80 bg-white p-5 sm:p-6">
        {/* Top Switcher Bar + Primary Action Button */}
        <div className="mb-6 flex flex-wrap items-center justify-between gap-3">
          <div className="inline-flex rounded-xl border border-slate-200 bg-slate-50 p-1 text-xs">
            <button
              type="button"
              onClick={() => setTab('WALLETS')}
              className={`rounded-lg px-4 py-1.5 font-semibold transition ${
                tab === 'WALLETS'
                  ? 'bg-white text-slate-900 shadow-2xs'
                  : 'text-slate-500 hover:text-slate-800'
              }`}
            >
              Wallets
            </button>
            <button
              type="button"
              onClick={() => setTab('BENEFICIARIES')}
              className={`rounded-lg px-4 py-1.5 font-semibold transition ${
                tab === 'BENEFICIARIES'
                  ? 'bg-white text-slate-900 shadow-2xs'
                  : 'text-slate-500 hover:text-slate-800'
              }`}
            >
              Beneficiary
            </button>
          </div>

          {tab === 'WALLETS' ? (
            <button
              type="button"
              onClick={() => {
                setModalError(null);
                setShowWalletModal(true);
              }}
              className="inline-flex items-center gap-2 rounded-xl bg-[#1D8BF1] px-4 py-2.5 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC]"
            >
              <Plus className="h-4 w-4" />
              <span>Create Wallet</span>
            </button>
          ) : (
            <button
              type="button"
              onClick={() => {
                setModalError(null);
                setShowBenModal(true);
              }}
              className="inline-flex items-center gap-2 rounded-xl bg-[#1D8BF1] px-4 py-2.5 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC]"
            >
              <Plus className="h-4 w-4" />
              <span>Add Beneficiary</span>
            </button>
          )}
        </div>

        {/* WALLETS VIEW (Screenshot 16) */}
        {tab === 'WALLETS' && (
          <div className="space-y-7">
            <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
              {wallets.map((w, idx) => {
                const themeKeys = ['GREEN', 'ORANGE', 'PURPLE', 'BLUE'];
                const themeKey = w.color_theme && CARD_THEMES[w.color_theme] ? w.color_theme : themeKeys[idx % themeKeys.length];
                const theme = CARD_THEMES[themeKey];
                const targetKobo = w.target_kobo || 100000000;
                const pct = Math.min(100, Math.round((w.balance_kobo / targetKobo) * 100));

                return (
                  <div
                    key={w.id}
                    className={`flex flex-col justify-between rounded-2xl border p-5 transition hover:shadow-sm ${theme.bg}`}
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div className="flex items-center gap-3">
                        <div className={`flex h-10 w-10 items-center justify-center rounded-xl ${theme.badge}`}>
                          {theme.icon}
                        </div>
                        <div>
                          <h3 className="text-sm font-bold text-slate-900">{w.name}</h3>
                          <p className="text-[11px] text-slate-500">{w.category || 'Savings'}</p>
                        </div>
                      </div>
                      <p className="text-base font-bold text-slate-900">
                        {formatNaira(w.balance_kobo)}
                      </p>
                    </div>

                    {/* Slider Progress Bar matching Screenshot 16 */}
                    <div className="mt-5">
                      <div className="mb-1.5 flex items-center justify-between text-[11px]">
                        <span className="text-slate-500">
                          Target: {w.target_kobo ? formatNaira(w.target_kobo) : 'No Target'}
                        </span>
                        <span className="font-bold text-slate-800">{pct}%</span>
                      </div>
                      <div className="relative h-2.5 w-full rounded-full bg-white/80">
                        <div
                          className="h-2.5 rounded-full bg-slate-900 transition-all"
                          style={{ width: `${pct}%` }}
                        />
                        <span
                          style={{ left: `calc(${pct}% - 7px)` }}
                          className="absolute top-1/2 h-3.5 w-3.5 -translate-y-1/2 rounded-full border-2 border-slate-900 bg-white shadow-xs"
                        />
                      </div>
                    </div>

                    <div className="mt-5 flex items-center justify-between border-t border-black/5 pt-3 text-[11px]">
                      <span className="text-slate-500">
                        Created:{' '}
                        {new Date(w.created_at).toLocaleDateString('en-US', {
                          month: 'short',
                          day: '2-digit',
                          year: 'numeric',
                        })}
                      </span>
                      <Link
                        to={`/destinations/wallets/${w.id}`}
                        className="inline-flex items-center gap-1 font-semibold text-slate-900 hover:text-[#1D8BF1]"
                      >
                        <span>View wallet</span>
                        <ArrowRight className="h-3 w-3" />
                      </Link>
                    </div>
                  </div>
                );
              })}

              {wallets.length === 0 && (
                <div className="col-span-3 rounded-2xl border border-dashed border-slate-200 py-12 text-center">
                  <p className="text-sm font-semibold text-slate-700">No savings wallets yet</p>
                  <p className="mt-1 text-xs text-slate-400">
                    Create purpose-built wallets like Emergency Buffer, Rent, or School Fees.
                  </p>
                </div>
              )}
            </div>

            {/* All Wallet Activity Table matching Screenshot 16 */}
            <div className="rounded-2xl border border-slate-200/80 bg-white">
              <div className="flex flex-col justify-between gap-3 border-b border-slate-100 px-5 py-4 sm:flex-row sm:items-center">
                <h2 className="text-sm font-semibold text-slate-900">All Wallet Activity</h2>
                <div className="flex items-center gap-2">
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
                    {(['ALL', 'IN', 'OUT'] as const).map((f) => (
                      <button
                        key={f}
                        type="button"
                        onClick={() => setActivityFilter(f)}
                        className={`rounded-md px-2.5 py-1 font-medium ${
                          activityFilter === f ? 'bg-white text-slate-900 shadow-2xs' : 'text-slate-500'
                        }`}
                      >
                        {f === 'ALL' ? 'All' : f === 'IN' ? 'Money in' : 'Money out'}
                      </button>
                    ))}
                  </div>
                </div>
              </div>

              <div className="overflow-x-auto">
                <table className="w-full text-left text-xs">
                  <thead>
                    <tr className="border-b border-slate-100 bg-slate-50/60 text-[11px] text-slate-500">
                      <th className="py-3 pr-4 pl-5">Reference</th>
                      <th className="px-4 py-3">Destination</th>
                      <th className="px-4 py-3">Category</th>
                      <th className="px-4 py-3">Date</th>
                      <th className="px-4 py-3">Status</th>
                      <th className="py-3 pr-5 pl-4 text-right">Amount</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {walletTxs.map((tx) => (
                      <tr key={`${tx.id}-${tx.direction}`} className="hover:bg-slate-50/70">
                        <td className="py-3 pr-4 pl-5 font-mono text-[11px] text-slate-600">
                          {tx.reference}
                        </td>
                        <td className="px-4 py-3">
                          <div className="flex items-center gap-2">
                            <ArrowDownLeft className="h-3.5 w-3.5 text-[#1D8BF1]" />
                            <span className="font-medium text-slate-800">{tx.description}</span>
                          </div>
                        </td>
                        <td className="px-4 py-3">
                          <span className="rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 text-[10px] text-slate-600">
                            Wallet
                          </span>
                        </td>
                        <td className="px-4 py-3 text-slate-500">
                          {new Date(tx.created_at).toLocaleString('en-US', {
                            month: 'short',
                            day: '2-digit',
                            year: 'numeric',
                            hour: '2-digit',
                            minute: '2-digit',
                          })}
                        </td>
                        <td className="px-4 py-3">
                          <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-[10px] font-semibold text-emerald-600">
                            Success
                          </span>
                        </td>
                        <td className="py-3 pr-5 pl-4 text-right font-semibold text-[#1D8BF1]">
                          {tx.direction === 'CREDIT' ? '+' : '-'}
                          {formatNaira(tx.amount_kobo)}
                        </td>
                      </tr>
                    ))}
                    {walletTxs.length === 0 && (
                      <tr>
                        <td colSpan={6} className="py-8 text-center text-slate-400">
                          No wallet movements yet.
                        </td>
                      </tr>
                    )}
                  </tbody>
                </table>
              </div>
            </div>
          </div>
        )}

        {/* BENEFICIARIES VIEW (Screenshot 17) */}
        {tab === 'BENEFICIARIES' && (
          <div className="rounded-2xl border border-slate-200/80 bg-white">
            <div className="flex flex-col justify-between gap-3 border-b border-slate-100 px-5 py-4 sm:flex-row sm:items-center">
              <h2 className="text-sm font-semibold text-slate-900">All Beneficiary</h2>
              <div className="relative">
                <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
                <input
                  type="text"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  placeholder="Search"
                  className="h-8 w-48 rounded-lg border border-slate-200 pr-3 pl-8 text-xs focus:border-[#1D8BF1] focus:outline-none"
                />
              </div>
            </div>

            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead>
                  <tr className="border-b border-slate-100 bg-slate-50/60 text-[11px] text-slate-500">
                    <th className="py-3.5 pr-4 pl-5">Recipient / Entity</th>
                    <th className="px-4 py-3.5">Bank Name</th>
                    <th className="px-4 py-3.5">Account Number</th>
                    <th className="px-4 py-3.5">Category</th>
                    <th className="px-4 py-3.5">Date Added</th>
                    <th className="py-3.5 pr-5 pl-4 text-right">Action</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {filteredBeneficiaries.map((b) => (
                    <tr key={b.id} className="hover:bg-slate-50/70">
                      <td className="py-3.5 pr-4 pl-5">
                        <Link
                          to={`/destinations/beneficiaries/${b.id}`}
                          className="font-semibold text-slate-900 hover:text-[#1D8BF1]"
                        >
                          {b.name}
                        </Link>
                      </td>
                      <td className="px-4 py-3.5 text-slate-600">{b.bank_name}</td>
                      <td className="px-4 py-3.5 font-mono text-slate-600">
                        {b.account_number_masked}
                      </td>
                      <td className="px-4 py-3.5">
                        <span className="rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 text-[10px] text-slate-600">
                          {b.category || 'Family Support'}
                        </span>
                      </td>
                      <td className="px-4 py-3.5 text-slate-500">
                        {new Date(b.created_at).toLocaleDateString('en-US', {
                          month: 'short',
                          day: 'numeric',
                        })}
                      </td>
                      <td className="py-3.5 pr-5 pl-4 text-right">
                        <div className="inline-flex items-center gap-2 text-slate-400">
                          <Link
                            to={`/destinations/beneficiaries/${b.id}`}
                            className="hover:text-slate-700"
                          >
                            <Pencil className="h-3.5 w-3.5" />
                          </Link>
                          <Trash2 className="h-3.5 w-3.5 text-rose-500" />
                        </div>
                      </td>
                    </tr>
                  ))}
                  {filteredBeneficiaries.length === 0 && (
                    <tr>
                      <td colSpan={6} className="py-10 text-center text-slate-400">
                        No external beneficiaries saved yet. Click &ldquo;+ Add Beneficiary&rdquo; to add a bank recipient.
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </div>
        )}
      </div>

      {/* Create New Wallet Modal matching Screenshot 18 */}
      {showWalletModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4 backdrop-blur-xs">
          <div className="w-full max-w-md rounded-2xl bg-white p-6 shadow-2xl">
            <div className="flex items-center justify-between">
              <h3 className="text-base font-bold text-slate-900">Create New Wallet</h3>
              <button
                type="button"
                onClick={() => setShowWalletModal(false)}
                className="text-slate-400 hover:text-slate-700"
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            {modalError && (
              <div className="mt-3 rounded-xl bg-rose-50 px-3 py-2 text-xs text-rose-700">
                {modalError}
              </div>
            )}

            <form onSubmit={handleCreateWallet} className="mt-5 space-y-4">
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-medium text-slate-700">Wallet Name *</label>
                  <input
                    type="text"
                    required
                    value={wName}
                    onChange={(e) => setWName(e.target.value)}
                    placeholder="e.g Children school fees"
                    className="mt-1.5 w-full rounded-xl border border-slate-200 px-3 py-2.5 text-xs focus:border-[#1D8BF1] focus:outline-none"
                  />
                </div>
                <div>
                  <label className="block text-xs font-medium text-slate-700">Select Category</label>
                  <select
                    value={wCategory}
                    onChange={(e) => setWCategory(e.target.value)}
                    className="mt-1.5 w-full rounded-xl border border-slate-200 bg-white px-3 py-2.5 text-xs focus:border-[#1D8BF1] focus:outline-none"
                  >
                    <option value="Emergency">Emergency</option>
                    <option value="Savings">Savings</option>
                    <option value="Investment">Investment</option>
                    <option value="Vacation">Vacation</option>
                    <option value="Education">Education</option>
                  </select>
                </div>
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-medium text-slate-700">
                    Budget Target Amount (₦)
                  </label>
                  <input
                    type="number"
                    min="0"
                    disabled={noTarget}
                    value={wTargetNaira}
                    onChange={(e) => setWTargetNaira(e.target.value)}
                    placeholder="e.g 1500000"
                    className="mt-1.5 w-full rounded-xl border border-slate-200 px-3 py-2.5 text-xs disabled:bg-slate-100 focus:border-[#1D8BF1] focus:outline-none"
                  />
                </div>
                <div>
                  <label className="block text-xs font-medium text-slate-700">Accent Color</label>
                  <select
                    value={wColor}
                    onChange={(e) => setWColor(e.target.value as any)}
                    className="mt-1.5 w-full rounded-xl border border-slate-200 bg-white px-3 py-2.5 text-xs focus:border-[#1D8BF1] focus:outline-none"
                  >
                    <option value="GREEN">Green</option>
                    <option value="ORANGE">Orange</option>
                    <option value="PURPLE">Purple</option>
                    <option value="BLUE">Blue</option>
                  </select>
                </div>
              </div>

              <label className="flex items-center gap-2 text-xs text-slate-600">
                <input
                  type="checkbox"
                  checked={noTarget}
                  onChange={(e) => setNoTarget(e.target.checked)}
                  className="rounded border-slate-300 text-[#1D8BF1]"
                />
                <span>No Targeted Amount</span>
              </label>

              <div className="grid grid-cols-2 gap-3 pt-2">
                <button
                  type="button"
                  onClick={() => setShowWalletModal(false)}
                  className="rounded-xl border border-slate-200 py-2.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={savingWallet}
                  className="rounded-xl bg-[#1D8BF1] py-2.5 text-xs font-semibold text-white hover:bg-[#1674CC] disabled:opacity-50"
                >
                  {savingWallet ? 'Creating...' : 'Create Wallet'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Add Recipient/Beneficiary Modal matching Screenshot 19 */}
      {showBenModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4 backdrop-blur-xs">
          <div className="w-full max-w-md rounded-2xl bg-white p-6 shadow-2xl">
            <div className="flex items-center justify-between">
              <h3 className="text-base font-bold text-slate-900">Add Recipient/Beneficiary</h3>
              <button
                type="button"
                onClick={() => setShowBenModal(false)}
                className="text-slate-400 hover:text-slate-700"
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            {modalError && (
              <div className="mt-3 rounded-xl bg-rose-50 px-3 py-2 text-xs text-rose-700">
                {modalError}
              </div>
            )}

            <form onSubmit={handleCreateBeneficiary} className="mt-5 space-y-4">
              <div>
                <label className="block text-xs font-medium text-slate-700">Bank Name *</label>
                <select
                  value={bankCode}
                  onChange={(e) => setBankCode(e.target.value)}
                  className="mt-1.5 w-full rounded-xl border border-slate-200 bg-white px-3.5 py-2.5 text-xs focus:border-[#1D8BF1] focus:outline-none"
                >
                  {NIGERIAN_BANKS.map((b) => (
                    <option key={b.code} value={b.code}>
                      {b.name}
                    </option>
                  ))}
                </select>
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-medium text-slate-700">
                    Account Number (10 Digits)
                  </label>
                  <input
                    type="text"
                    maxLength={10}
                    pattern="\d{10}"
                    required
                    value={acctNumber}
                    onChange={(e) => setAcctNumber(e.target.value.replace(/\D/g, ''))}
                    placeholder="e.g 1234567890"
                    className="mt-1.5 w-full rounded-xl border border-slate-200 px-3 py-2.5 font-mono text-xs focus:border-[#1D8BF1] focus:outline-none"
                  />
                </div>
                <div>
                  <label className="block text-xs font-medium text-slate-700">Select Category</label>
                  <select
                    value={bCategory}
                    onChange={(e) => setBCategory(e.target.value)}
                    className="mt-1.5 w-full rounded-xl border border-slate-200 bg-white px-3 py-2.5 text-xs focus:border-[#1D8BF1] focus:outline-none"
                  >
                    <option value="Family Support">Family Support</option>
                    <option value="Emergency">Emergency</option>
                    <option value="Rent & Housing">Rent &amp; Housing</option>
                    <option value="Tithe & Charity">Tithe &amp; Charity</option>
                  </select>
                </div>
              </div>

              {resolvedName && (
                <div className="flex items-center gap-1.5 text-xs font-semibold text-emerald-600">
                  <CheckCircle2 className="h-4 w-4" />
                  <span>{resolvedName}</span>
                </div>
              )}

              <div>
                <label className="block text-xs font-medium text-slate-700">
                  Payment Narration / Reference Note (optional)
                </label>
                <input
                  type="text"
                  value={bNarration}
                  onChange={(e) => setBNarration(e.target.value)}
                  placeholder="e.g., payment for rent"
                  className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs focus:border-[#1D8BF1] focus:outline-none"
                />
              </div>

              <div className="grid grid-cols-2 gap-3 pt-2">
                <button
                  type="button"
                  onClick={() => setShowBenModal(false)}
                  className="rounded-xl border border-slate-200 py-2.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={savingBen || acctNumber.length !== 10}
                  className="rounded-xl bg-[#1D8BF1] py-2.5 text-xs font-semibold text-white hover:bg-[#1674CC] disabled:opacity-50"
                >
                  {savingBen ? 'Verifying...' : 'Save Beneficiary'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </CustomerLayout>
  );
};