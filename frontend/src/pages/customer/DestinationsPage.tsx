import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  ChevronRight,
  Landmark,
  Plus,
  Users,
  Wallet as WalletIcon,
  X,
} from 'lucide-react';
import { CustomerLayout } from '../../components/CustomerLayout';
import { apiFetch, formatNaira } from '../../lib/api';

export const DestinationsPage: React.FC = () => {
  const [wallets, setWallets] = useState<any[]>([]);
  const [beneficiaries, setBeneficiaries] = useState<any[]>([]);
  const [tab, setTab] = useState<'WALLETS' | 'BENEFICIARIES'>('WALLETS');

  // Create Wallet Modal
  const [walletModalOpen, setWalletModalOpen] = useState(false);
  const [wName, setWName] = useState('');
  const [wCategory, setWCategory] = useState('Savings');
  const [wTarget, setWTarget] = useState('');
  const [wTheme, setWTheme] = useState('BLUE');

  // Create Beneficiary Modal
  const [benModalOpen, setBenModalOpen] = useState(false);
  const [bName, setBName] = useState('');
  const [bCategory, setBCategory] = useState('Family Support');
  const [bBankCode, setBBankCode] = useState('057');
  const [bBankName, setBBankName] = useState('Zenith Bank PLC');
  const [bAccount, setBAccount] = useState('');

  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadData = async () => {
    try {
      const [wRes, bRes] = await Promise.all([
        apiFetch<{ wallets: any[] }>('/api/v1/wallets'),
        apiFetch<{ beneficiaries: any[] }>('/api/v1/beneficiaries'),
      ]);
      setWallets(wRes.wallets || []);
      setBeneficiaries(bRes.beneficiaries || []);
    } catch {
      // ignore
    }
  };

  useEffect(() => {
    void loadData();
  }, []);

  const handleCreateWallet = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await apiFetch('/api/v1/wallets', {
        method: 'POST',
        body: JSON.stringify({
          name: wName.trim(),
          category: wCategory,
          target_kobo: wTarget ? Math.round(parseFloat(wTarget) * 100) : null,
          color_theme: wTheme,
        }),
      });
      setWName('');
      setWTarget('');
      setWalletModalOpen(false);
      await loadData();
    } catch (err: any) {
      setError(err?.message || 'Failed to create wallet');
    } finally {
      setBusy(false);
    }
  };

  const handleCreateBeneficiary = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await apiFetch('/api/v1/beneficiaries', {
        method: 'POST',
        body: JSON.stringify({
          name: bName.trim(),
          category: bCategory,
          bank_code: bBankCode,
          bank_name: bBankName,
          account_number: bAccount.trim(),
        }),
      });
      setBName('');
      setBAccount('');
      setBenModalOpen(false);
      await loadData();
    } catch (err: any) {
      setError(err?.message || 'Failed to add beneficiary');
    } finally {
      setBusy(false);
    }
  };

  const totalWalletBalance = wallets.reduce((sum, w) => sum + w.balance_kobo, 0);

  return (
    <CustomerLayout>
      <div className="mb-6 flex flex-col justify-between gap-4 sm:flex-row sm:items-center">
        <div>
          <h1 className="text-xl font-bold text-slate-900">Destinations</h1>
          <p className="mt-1 text-xs text-slate-500">
            Manage internal goal wallets and external bank payout beneficiaries.
          </p>
        </div>

        <div className="flex items-center gap-2.5">
          <button
            type="button"
            onClick={() => {
              setError(null);
              setBenModalOpen(true);
            }}
            className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-4 py-2.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
          >
            <Users className="h-3.5 w-3.5 text-[#1D8BF1]" />
            <span>Add Beneficiary</span>
          </button>
          <button
            type="button"
            onClick={() => {
              setError(null);
              setWalletModalOpen(true);
            }}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[#1D8BF1] px-4 py-2.5 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC]"
          >
            <Plus className="h-3.5 w-3.5" />
            <span>Create Wallet</span>
          </button>
        </div>
      </div>

      {/* Summary Strip */}
      <div className="mb-6 grid grid-cols-1 gap-4 sm:grid-cols-3">
        <div className="rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-5">
          <p className="text-xs font-medium text-slate-600">Total Saved in Wallets</p>
          <p className="mt-2 text-2xl font-bold text-slate-900">
            {formatNaira(totalWalletBalance)}
          </p>
          <p className="mt-1 text-[11px] text-slate-500">{wallets.length} active goal wallets</p>
        </div>
        <div className="rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-5">
          <p className="text-xs font-medium text-slate-600">Verified Beneficiaries</p>
          <p className="mt-2 text-2xl font-bold text-slate-900">{beneficiaries.length}</p>
          <p className="mt-1 text-[11px] text-slate-500">External bank accounts</p>
        </div>
        <div className="rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-5">
          <p className="text-xs font-medium text-slate-600">Payout Rail</p>
          <p className="mt-2 text-2xl font-bold text-slate-900">NIP Instant</p>
          <p className="mt-1 text-[11px] text-emerald-600">Automated on salary arrival</p>
        </div>
      </div>

      {/* Tabs */}
      <div className="mb-5 inline-flex rounded-xl border border-slate-200 bg-slate-50 p-1 text-xs">
        <button
          type="button"
          onClick={() => setTab('WALLETS')}
          className={`rounded-lg px-4 py-2 font-semibold ${
            tab === 'WALLETS' ? 'bg-white text-slate-900 shadow-2xs' : 'text-slate-500'
          }`}
        >
          Wallets ({wallets.length})
        </button>
        <button
          type="button"
          onClick={() => setTab('BENEFICIARIES')}
          className={`rounded-lg px-4 py-2 font-semibold ${
            tab === 'BENEFICIARIES' ? 'bg-white text-slate-900 shadow-2xs' : 'text-slate-500'
          }`}
        >
          Beneficiaries ({beneficiaries.length})
        </button>
      </div>

      {tab === 'WALLETS' ? (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
          {wallets.map((w) => {
            const pct =
              w.target_kobo && w.target_kobo > 0
                ? Math.min(100, Math.round((w.balance_kobo / w.target_kobo) * 100))
                : 0;
            return (
              <Link
                key={w.id}
                to={`/destinations/wallets/${w.id}`}
                className="group rounded-2xl border border-slate-200/80 bg-white p-5 transition hover:border-[#1D8BF1]"
              >
                <div className="flex items-start justify-between">
                  <div className="flex items-center gap-3">
                    <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-[#F2F8FF] text-[#1D8BF1]">
                      <WalletIcon className="h-5 w-5" />
                    </div>
                    <div>
                      <h3 className="text-sm font-bold text-slate-900 group-hover:text-[#1D8BF1]">
                        {w.name}
                      </h3>
                      <p className="text-[11px] text-slate-400">{w.category || 'Savings'}</p>
                    </div>
                  </div>
                  <ChevronRight className="h-4 w-4 text-slate-400" />
                </div>

                <p className="mt-5 text-2xl font-extrabold text-slate-900">
                  {formatNaira(w.balance_kobo)}
                </p>

                {w.target_kobo ? (
                  <div className="mt-4">
                    <div className="flex justify-between text-[11px] text-slate-500">
                      <span>Target: {formatNaira(w.target_kobo)}</span>
                      <span className="font-semibold text-[#1D8BF1]">{pct}%</span>
                    </div>
                    <div className="mt-1.5 h-2 w-full overflow-hidden rounded-full bg-slate-100">
                      <div
                        style={{ width: `${pct}%` }}
                        className="h-full rounded-full bg-[#1D8BF1]"
                      />
                    </div>
                  </div>
                ) : (
                  <p className="mt-4 text-[11px] text-slate-400">Open-ended savings pocket</p>
                )}
              </Link>
            );
          })}

          {wallets.length === 0 && (
            <div className="col-span-full rounded-2xl border border-dashed border-slate-200 bg-white py-14 text-center">
              <p className="text-sm font-bold text-slate-800">No wallets yet</p>
              <p className="mt-1 text-xs text-slate-400">
                Create your first savings wallet to begin splitting your salary.
              </p>
            </div>
          )}
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
          {beneficiaries.map((b) => (
            <Link
              key={b.id}
              to={`/destinations/beneficiaries/${b.id}`}
              className="group rounded-2xl border border-slate-200/80 bg-white p-5 transition hover:border-[#1D8BF1]"
            >
              <div className="flex items-start justify-between">
                <div className="flex items-center gap-3">
                  <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-slate-900 text-white">
                    <Landmark className="h-5 w-5" />
                  </div>
                  <div>
                    <h3 className="text-sm font-bold text-slate-900 group-hover:text-[#1D8BF1]">
                      {b.name}
                    </h3>
                    <p className="text-[11px] text-slate-400">{b.bank_name}</p>
                  </div>
                </div>
                <ChevronRight className="h-4 w-4 text-slate-400" />
              </div>

              <div className="mt-5 flex items-center justify-between border-t border-slate-100 pt-3 text-xs">
                <span className="font-mono font-semibold text-slate-700">{b.account_number}</span>
                <span className="rounded-full bg-slate-100 px-2.5 py-0.5 text-[10px] font-medium text-slate-600">
                  {b.category || 'Recipient'}
                </span>
              </div>
            </Link>
          ))}

          {beneficiaries.length === 0 && (
            <div className="col-span-full rounded-2xl border border-dashed border-slate-200 bg-white py-14 text-center">
              <p className="text-sm font-bold text-slate-800">No beneficiaries added yet</p>
              <p className="mt-1 text-xs text-slate-400">
                Add external Nigerian bank recipients for automated monthly payouts.
              </p>
            </div>
          )}
        </div>
      )}

      {/* Create Wallet Modal */}
      {walletModalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-xs">
          <div className="w-full max-w-md rounded-3xl bg-white p-6 shadow-2xl">
            <div className="flex items-center justify-between">
              <h3 className="text-base font-bold text-slate-900">Create New Wallet</h3>
              <button
                type="button"
                onClick={() => setWalletModalOpen(false)}
                className="text-slate-400 hover:text-slate-700"
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            {error && (
              <div className="mt-3 rounded-xl bg-rose-50 px-3.5 py-2 text-xs text-rose-700">
                {error}
              </div>
            )}

            <form onSubmit={handleCreateWallet} className="mt-4 space-y-4">
              <div>
                <label className="block text-xs font-medium text-slate-700">Wallet Name *</label>
                <input
                  type="text"
                  required
                  value={wName}
                  onChange={(e) => setWName(e.target.value)}
                  placeholder="e.g. Rent & Housing"
                  className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs"
                />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-medium text-slate-700">Category</label>
                  <select
                    value={wCategory}
                    onChange={(e) => setWCategory(e.target.value)}
                    className="mt-1.5 w-full rounded-xl border border-slate-200 bg-white px-3 py-2.5 text-xs"
                  >
                    <option value="Savings">Savings</option>
                    <option value="Emergency">Emergency</option>
                    <option value="Rent">Rent</option>
                    <option value="Investment">Investment</option>
                  </select>
                </div>
                <div>
                  <label className="block text-xs font-medium text-slate-700">Accent Theme</label>
                  <select
                    value={wTheme}
                    onChange={(e) => setWTheme(e.target.value)}
                    className="mt-1.5 w-full rounded-xl border border-slate-200 bg-white px-3 py-2.5 text-xs"
                  >
                    <option value="BLUE">Sky Blue</option>
                    <option value="GREEN">Emerald Green</option>
                    <option value="PURPLE">Royal Purple</option>
                  </select>
                </div>
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-700">
                  Target Amount (NGN, Optional)
                </label>
                <input
                  type="number"
                  min="0"
                  step="0.01"
                  value={wTarget}
                  onChange={(e) => setWTarget(e.target.value)}
                  placeholder="e.g. 1500000"
                  className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs"
                />
              </div>
              <button
                type="submit"
                disabled={busy}
                className="w-full rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white hover:bg-[#1674CC] disabled:opacity-50"
              >
                {busy ? 'Creating...' : 'Create Wallet'}
              </button>
            </form>
          </div>
        </div>
      )}

      {/* Add Beneficiary Modal */}
      {benModalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-xs">
          <div className="w-full max-w-md rounded-3xl bg-white p-6 shadow-2xl">
            <div className="flex items-center justify-between">
              <h3 className="text-base font-bold text-slate-900">Add Payout Beneficiary</h3>
              <button
                type="button"
                onClick={() => setBenModalOpen(false)}
                className="text-slate-400 hover:text-slate-700"
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            {error && (
              <div className="mt-3 rounded-xl bg-rose-50 px-3.5 py-2 text-xs text-rose-700">
                {error}
              </div>
            )}

            <form onSubmit={handleCreateBeneficiary} className="mt-4 space-y-4">
              <div>
                <label className="block text-xs font-medium text-slate-700">Bank *</label>
                <select
                  value={bBankCode}
                  onChange={(e) => {
                    setBBankCode(e.target.value);
                    setBBankName(e.target.options[e.target.selectedIndex].text);
                  }}
                  className="mt-1.5 w-full rounded-xl border border-slate-200 bg-white px-3.5 py-2.5 text-xs"
                >
                  <option value="057">Zenith Bank PLC</option>
                  <option value="058">Guaranty Trust Bank</option>
                  <option value="044">Access Bank</option>
                  <option value="011">First Bank of Nigeria</option>
                  <option value="033">United Bank for Africa</option>
                </select>
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-700">
                  10-Digit Account Number *
                </label>
                <input
                  type="text"
                  required
                  maxLength={10}
                  pattern="\d{10}"
                  value={bAccount}
                  onChange={(e) => setBAccount(e.target.value.replace(/\D/g, ''))}
                  placeholder="0123456789"
                  className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 font-mono text-xs"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-700">Account Name *</label>
                <input
                  type="text"
                  required
                  value={bName}
                  onChange={(e) => setBName(e.target.value)}
                  placeholder="e.g. Mrs. Folake Adeyemi"
                  className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-700">Category</label>
                <input
                  type="text"
                  value={bCategory}
                  onChange={(e) => setBCategory(e.target.value)}
                  className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs"
                />
              </div>
              <button
                type="submit"
                disabled={busy}
                className="w-full rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white hover:bg-[#1674CC] disabled:opacity-50"
              >
                {busy ? 'Saving...' : 'Save Beneficiary'}
              </button>
            </form>
          </div>
        </div>
      )}
    </CustomerLayout>
  );
};