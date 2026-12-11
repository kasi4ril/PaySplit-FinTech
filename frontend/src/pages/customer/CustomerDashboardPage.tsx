import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowDownLeft,
  ArrowUpRight,
  Building2,
  Check,
  CheckCircle2,
  ChevronRight,
  Copy,
  Download,
  Play,
  Plus,
  Sparkles,
  Users,
  Wallet as WalletIcon,
  X,
} from 'lucide-react';
import { CustomerLayout } from '../../components/CustomerLayout';
import { useAuth } from '../../context/AuthContext';
import { apiFetch, formatNaira, getStoredToken } from '../../lib/api';

export const CustomerDashboardPage: React.FC = () => {
  const { user, refreshUser } = useAuth();
  const [dashboard, setDashboard] = useState<any>(null);
  const [wallets, setWallets] = useState<any[]>([]);
  const [beneficiaries, setBeneficiaries] = useState<any[]>([]);
  const [rules, setRules] = useState<any[]>([]);
  const [transactions, setTransactions] = useState<any[]>([]);
  const [copied, setCopied] = useState(false);
  const [runningSplit, setRunningSplit] = useState(false);
  const [bannerMsg, setBannerMsg] = useState<string | null>(null);

  // "Configure your Salary Partitions" 4-step wizard modal (Screenshots 22-26)
  const [wizardOpen, setWizardOpen] = useState(false);
  const [wizardStep, setWizardStep] = useState<1 | 2 | 3 | 4>(1);
  const [payday, setPayday] = useState(25);
  const [wName, setWName] = useState('Emergency Buffer');
  const [wCat, setWCat] = useState('Emergency');
  const [wTarget, setWTarget] = useState('1000000');
  const [bBankCode, setBBankCode] = useState('057');
  const [bBankName, setBBankName] = useState('Zenith Bank PLC');
  const [bAcct, setBAcct] = useState('');
  const [bName, setBName] = useState('');
  const [rName, setRName] = useState('Emergency Savings');
  const [rDestType, setRDestType] = useState<'WALLET' | 'BENEFICIARY'>('WALLET');
  const [rAllocType, setRAllocType] = useState<'FIXED' | 'PERCENTAGE'>('PERCENTAGE');
  const [rAllocVal, setRAllocVal] = useState('20');
  const [wizardBusy, setWizardBusy] = useState(false);

  const loadAll = async () => {
    try {
      const [dash, wRes, bRes, rRes, txRes] = await Promise.all([
        apiFetch<any>('/api/v1/dashboard'),
        apiFetch<{ wallets: any[] }>('/api/v1/wallets'),
        apiFetch<{ beneficiaries: any[] }>('/api/v1/beneficiaries'),
        apiFetch<{ rules: any[] }>('/api/v1/split-rules'),
        apiFetch<{ transactions: any[] }>('/api/v1/transactions'),
      ]);
      setDashboard(dash);
      setWallets(wRes.wallets || []);
      setBeneficiaries(bRes.beneficiaries || []);
      setRules(rRes.rules || []);
      setTransactions(txRes.transactions || []);
    } catch {
      // ignore
    }
  };

  useEffect(() => {
    void loadAll();
  }, []);

  const copyAccountNumber = () => {
    const acct = dashboard?.virtual_account?.account_number;
    if (!acct) return;
    void navigator.clipboard.writeText(acct);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  const handleManualSplit = async () => {
    setRunningSplit(true);
    setBannerMsg(null);
    try {
      const res = await apiFetch<any>('/api/v1/splits/execute', { method: 'POST' });
      setBannerMsg(
        `Split executed (${res.status}): distributed ${formatNaira(res.total_allocated_kobo)} across active rules.`
      );
      await loadAll();
    } catch (err: any) {
      setBannerMsg(err?.message || 'Unable to execute split right now.');
    } finally {
      setRunningSplit(false);
    }
  };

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

  // Wizard step handlers
  const handleStep1Save = async () => {
    setWizardBusy(true);
    try {
      await apiFetch('/api/v1/profile', {
        method: 'PUT',
        body: JSON.stringify({
          first_name: user?.first_name || 'Customer',
          last_name: user?.last_name || 'User',
          country_code: user?.country_code || 'NG',
          phone_e164: user?.phone_e164 || '+2348000000000',
          expected_salary_day: Number(payday),
        }),
      });
      await refreshUser();
      setWizardStep(2);
    } finally {
      setWizardBusy(false);
    }
  };

  const handleStep2Save = async () => {
    setWizardBusy(true);
    try {
      if (wName.trim()) {
        await apiFetch('/api/v1/wallets', {
          method: 'POST',
          body: JSON.stringify({
            name: wName.trim(),
            category: wCat,
            target_kobo: wTarget ? Math.round(parseFloat(wTarget) * 100) : null,
            color_theme: 'GREEN',
          }),
        });
        await loadAll();
      }
      setWizardStep(3);
    } finally {
      setWizardBusy(false);
    }
  };

  const handleStep3Save = async () => {
    setWizardBusy(true);
    try {
      if (bAcct.length === 10) {
        await apiFetch('/api/v1/beneficiaries', {
          method: 'POST',
          body: JSON.stringify({
            name: bName.trim() || `Recipient (${bAcct.slice(-4)})`,
            category: 'Family Support',
            bank_code: bBankCode,
            bank_name: bBankName,
            account_number: bAcct,
          }),
        });
        await loadAll();
      }
      setWizardStep(4);
    } finally {
      setWizardBusy(false);
    }
  };

  const handleStep4Finish = async () => {
    setWizardBusy(true);
    try {
      const targetId =
        rDestType === 'WALLET' ? wallets[0]?.id : beneficiaries[0]?.id;
      if (targetId && rName.trim() && rAllocVal) {
        const val = Math.round(parseFloat(rAllocVal) * 100);
        await apiFetch('/api/v1/split-rules', {
          method: 'POST',
          body: JSON.stringify({
            name: rName.trim(),
            destination_type: rDestType,
            destination_id: targetId,
            allocation_type: rAllocType,
            allocation_value: val,
            priority: 1,
            activate: true,
          }),
        });
      }
      await loadAll();
      setWizardOpen(false);
      setWizardStep(1);
    } finally {
      setWizardBusy(false);
    }
  };

  const salaryBalKobo = dashboard?.salary_balance_kobo ?? 0;
  const totalWalletKobo = wallets.reduce((acc, w) => acc + w.balance_kobo, 0);
  const activeRuleCount = rules.filter((r) => r.status === 'ACTIVE').length;
  const va = dashboard?.virtual_account;

  return (
    <CustomerLayout>
      {/* Dark Navy Hero Card matching Screenshots 22-26 */}
      <div className="mb-6 rounded-3xl bg-gradient-to-r from-[#0B1528] via-[#10203B] to-[#13294B] p-6 text-white shadow-sm sm:p-7">
        {/* Top Virtual Account Pill */}
        <div className="mb-5 flex justify-center">
          <div className="inline-flex items-center gap-2.5 rounded-full border border-white/15 bg-white/10 px-4 py-1.5 text-xs backdrop-blur">
            <Building2 className="h-3.5 w-3.5 text-sky-300" />
            <span className="text-slate-300">{va?.bank_name || 'Providus Bank'}:</span>
            <span className="font-mono font-bold tracking-wider text-white">
              {va?.account_number || 'Pending KYC'}
            </span>
            {va?.account_number && (
              <button
                type="button"
                onClick={copyAccountNumber}
                className="ml-1 inline-flex items-center gap-1 rounded-full bg-white/15 px-2 py-0.5 text-[10px] font-semibold text-sky-200 hover:bg-white/25"
              >
                {copied ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
                <span>{copied ? 'Copied' : 'Copy'}</span>
              </button>
            )}
          </div>
        </div>

        <div className="flex flex-col justify-between gap-4 sm:flex-row sm:items-end">
          <div>
            <h1 className="text-2xl font-bold tracking-tight">
              Good Afternoon, {user?.first_name || 'Paul'}!
            </h1>
            <p className="mt-1 text-xs text-slate-300">
              {new Date().toLocaleDateString('en-US', {
                weekday: 'long',
                month: 'long',
                day: 'numeric',
                year: 'numeric',
              })}
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2.5">
            <button
              type="button"
              onClick={() => setWizardOpen(true)}
              className="inline-flex items-center gap-1.5 rounded-xl border border-white/20 bg-white/10 px-3.5 py-2 text-xs font-semibold text-white hover:bg-white/20"
            >
              <Sparkles className="h-3.5 w-3.5 text-sky-300" />
              <span>Setup Wizard</span>
            </button>

            <button
              type="button"
              onClick={downloadCSV}
              className="inline-flex items-center gap-1.5 rounded-xl border border-white/20 bg-white/10 px-3.5 py-2 text-xs font-semibold text-white hover:bg-white/20"
            >
              <Download className="h-3.5 w-3.5" />
              <span>Export</span>
            </button>

            <Link
              to="/split-rules"
              className="inline-flex items-center gap-1.5 rounded-xl bg-[#1D8BF1] px-4 py-2 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC]"
            >
              <Plus className="h-3.5 w-3.5" />
              <span>Add New Rule</span>
            </Link>
          </div>
        </div>
      </div>

      {bannerMsg && (
        <div className="mb-5 flex items-center justify-between rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-xs font-medium text-emerald-800">
          <span>{bannerMsg}</span>
          <button type="button" onClick={() => setBannerMsg(null)}>
            <X className="h-4 w-4" />
          </button>
        </div>
      )}

      {/* 3 Ice-Blue KPI Cards matching Screenshots 22-26 */}
      <div className="mb-6 grid grid-cols-1 gap-4 md:grid-cols-3">
        <div className="rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-5">
          <div className="flex items-center justify-between text-xs font-medium text-slate-600">
            <span>Salary Account Balance</span>
            <button
              type="button"
              disabled={runningSplit || salaryBalKobo <= 0}
              onClick={handleManualSplit}
              className="inline-flex items-center gap-1 rounded-lg bg-[#1D8BF1] px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-[#1674CC] disabled:bg-slate-200 disabled:text-slate-400"
            >
              <Play className="h-3 w-3" />
              <span>{runningSplit ? 'Splitting...' : 'Run Split Now'}</span>
            </button>
          </div>
          <p className="mt-3 text-2xl font-bold text-slate-900">{formatNaira(salaryBalKobo)}</p>
          <p className="mt-1 text-[11px] text-slate-500">
            Unallocated spendable balance in virtual account
          </p>
        </div>

        <div className="rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-5">
          <div className="flex items-center justify-between text-xs font-medium text-slate-600">
            <span>Total Savings Wallets</span>
            <ChevronRight className="h-4 w-4 text-slate-400" />
          </div>
          <p className="mt-3 text-2xl font-bold text-slate-900">{formatNaira(totalWalletKobo)}</p>
          <p className="mt-1 text-[11px] text-slate-500">
            Across {wallets.length} goal wallet{wallets.length === 1 ? '' : 's'}
          </p>
        </div>

        <div className="rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-5">
          <div className="flex items-center justify-between text-xs font-medium text-slate-600">
            <span>Next Split Run</span>
            <ChevronRight className="h-4 w-4 text-slate-400" />
          </div>
          <p className="mt-3 text-2xl font-bold text-slate-900">
            {user?.expected_salary_day ? `${user.expected_salary_day}th of month` : '25th of month'}
          </p>
          <p className="mt-1 text-[11px] font-semibold text-[#1D8BF1]">
            {activeRuleCount} active rule{activeRuleCount === 1 ? '' : 's'} ready
          </p>
        </div>
      </div>

      {/* Bottom Two-Column Section: Recent Activity & Splits + Wallets Summary (Screenshot 26) */}
      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
        <div className="rounded-2xl border border-slate-200/80 bg-white p-5 lg:col-span-2">
          <div className="mb-4 flex items-center justify-between">
            <h2 className="text-sm font-semibold text-slate-900">Recent Activity &amp; Splits</h2>
            <Link to="/transactions" className="text-xs font-medium text-[#1D8BF1] hover:underline">
              View full page &gt;
            </Link>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead>
                <tr className="border-b border-slate-100 bg-slate-50/60 text-[11px] text-slate-500">
                  <th className="py-2.5 pr-3 pl-3">Destination</th>
                  <th className="px-3 py-2.5">Type</th>
                  <th className="px-3 py-2.5">Date</th>
                  <th className="py-2.5 pr-3 pl-3 text-right">Amount</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {transactions.slice(0, 6).map((tx) => {
                  const isIn = tx.entry_type === 'SALARY_PAYIN';
                  return (
                    <tr key={`${tx.id}-${tx.account_type}-${tx.direction}`}>
                      <td className="py-3 pr-3 pl-3">
                        <div className="flex items-center gap-2">
                          {isIn ? (
                            <ArrowDownLeft className="h-3.5 w-3.5 text-emerald-600" />
                          ) : (
                            <ArrowUpRight className="h-3.5 w-3.5 text-[#1D8BF1]" />
                          )}
                          <span className="font-medium text-slate-800">{tx.description}</span>
                        </div>
                      </td>
                      <td className="px-3 py-3 text-slate-500">
                        {tx.entry_type.replace(/_/g, ' ')}
                      </td>
                      <td className="px-3 py-3 text-slate-500">
                        {new Date(tx.created_at).toLocaleDateString()}
                      </td>
                      <td
                        className={`py-3 pr-3 pl-3 text-right font-semibold ${
                          isIn ? 'text-emerald-600' : 'text-[#1D8BF1]'
                        }`}
                      >
                        {isIn ? '+' : '-'}
                        {formatNaira(tx.amount_kobo)}
                      </td>
                    </tr>
                  );
                })}
                {transactions.length === 0 && (
                  <tr>
                    <td colSpan={4} className="py-8 text-center text-slate-400">
                      No activity yet. Trigger a salary pay-in or run a manual split.
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </div>

        {/* Right Wallets Card matching Screenshot 26 */}
        <div className="rounded-2xl border border-slate-200/80 bg-white p-5">
          <div className="mb-4 flex items-center justify-between">
            <h2 className="text-sm font-semibold text-slate-900">Wallets</h2>
            <Link to="/destinations" className="text-xs font-medium text-[#1D8BF1] hover:underline">
              Manage &gt;
            </Link>
          </div>
          <div className="space-y-3">
            {wallets.slice(0, 4).map((w) => (
              <Link
                key={w.id}
                to={`/destinations/wallets/${w.id}`}
                className="flex items-center justify-between rounded-xl border border-slate-100 bg-slate-50/70 p-3.5 hover:border-sky-200"
              >
                <div className="flex items-center gap-3">
                  <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-emerald-600 text-white">
                    <WalletIcon className="h-4 w-4" />
                  </div>
                  <div>
                    <p className="text-xs font-bold text-slate-900">{w.name}</p>
                    <p className="text-[11px] text-slate-400">{w.category || 'Savings'}</p>
                  </div>
                </div>
                <p className="text-xs font-bold text-slate-900">{formatNaira(w.balance_kobo)}</p>
              </Link>
            ))}
            {wallets.length === 0 && (
              <p className="py-6 text-center text-xs text-slate-400">
                No wallets created yet.
              </p>
            )}
          </div>
        </div>
      </div>

      {/* Configure Your Salary Partitions Guided Wizard Modal (Screenshots 22-26) */}
      {wizardOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-xs">
          <div className="w-full max-w-lg rounded-3xl bg-white p-6 shadow-2xl sm:p-7">
            <div className="flex items-start justify-between">
              <div className="w-full text-center">
                <h3 className="text-base font-bold text-slate-900">
                  Configure your Salary Partitions
                </h3>
                <p className="mt-0.5 text-[11px] text-slate-500">
                  Complete 4 steps to activate automated payroll distribution
                </p>
              </div>
              <button
                type="button"
                onClick={() => setWizardOpen(false)}
                className="text-slate-400 hover:text-slate-700"
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            {/* 4-Step Progress Stepper */}
            <div className="my-5 grid grid-cols-4 gap-2 text-center text-[11px]">
              {[
                { step: 1, label: 'Income', sub: 'Salary Info', icon: Building2 },
                { step: 2, label: 'Wallets', sub: 'Savings Pocket', icon: WalletIcon },
                { step: 3, label: 'Recipients', sub: 'Beneficiary', icon: Users },
                { step: 4, label: 'Rules', sub: 'Split Strategy', icon: CheckCircle2 },
              ].map((s) => {
                const Icon = s.icon;
                const active = wizardStep >= s.step;
                return (
                  <div key={s.step} className="flex flex-col items-center">
                    <div
                      className={`flex h-9 w-9 items-center justify-center rounded-xl border ${
                        active
                          ? 'border-[#1D8BF1] bg-sky-50 text-[#1D8BF1]'
                          : 'border-slate-200 text-slate-400'
                      }`}
                    >
                      <Icon className="h-4 w-4" />
                    </div>
                    <p className="mt-1 font-semibold text-slate-800">{s.label}</p>
                    <p className="text-[10px] text-slate-400">{s.sub}</p>
                  </div>
                );
              })}
            </div>

            {wizardStep === 1 && (
              <div className="space-y-4">
                <p className="text-xs font-bold text-slate-800">Salary Income Source</p>
                <div>
                  <label className="block text-xs font-medium text-slate-600">
                    Expected Payday (Day of Month)
                  </label>
                  <select
                    value={payday}
                    onChange={(e) => setPayday(Number(e.target.value))}
                    className="mt-1.5 w-full rounded-xl border border-slate-200 bg-white px-3.5 py-2.5 text-xs"
                  >
                    {[15, 20, 25, 28, 30].map((d) => (
                      <option key={d} value={d}>
                        {d}th of every month
                      </option>
                    ))}
                  </select>
                </div>
                <div className="grid grid-cols-2 gap-3 pt-2">
                  <button
                    type="button"
                    onClick={() => setWizardStep(2)}
                    className="rounded-xl border border-slate-200 py-2.5 text-xs font-semibold text-slate-600"
                  >
                    Skip
                  </button>
                  <button
                    type="button"
                    disabled={wizardBusy}
                    onClick={handleStep1Save}
                    className="rounded-xl bg-[#1D8BF1] py-2.5 text-xs font-semibold text-white"
                  >
                    Next
                  </button>
                </div>
              </div>
            )}

            {wizardStep === 2 && (
              <div className="space-y-4">
                <p className="text-xs font-bold text-slate-800">Create First Wallet</p>
                <div className="grid grid-cols-2 gap-3">
                  <div>
                    <label className="block text-xs font-medium text-slate-600">Wallet Name</label>
                    <input
                      type="text"
                      value={wName}
                      onChange={(e) => setWName(e.target.value)}
                      className="mt-1.5 w-full rounded-xl border border-slate-200 px-3 py-2 text-xs"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-slate-600">Category</label>
                    <select
                      value={wCat}
                      onChange={(e) => setWCat(e.target.value)}
                      className="mt-1.5 w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs"
                    >
                      <option value="Emergency">Emergency</option>
                      <option value="Savings">Savings</option>
                      <option value="Rent">Rent</option>
                    </select>
                  </div>
                </div>
                <div>
                  <label className="block text-xs font-medium text-slate-600">
                    Target Amount (NGN)
                  </label>
                  <input
                    type="number"
                    value={wTarget}
                    onChange={(e) => setWTarget(e.target.value)}
                    className="mt-1.5 w-full rounded-xl border border-slate-200 px-3 py-2 text-xs"
                  />
                </div>
                <div className="grid grid-cols-2 gap-3 pt-2">
                  <button
                    type="button"
                    onClick={() => setWizardStep(1)}
                    className="rounded-xl border border-slate-200 py-2.5 text-xs font-semibold text-slate-600"
                  >
                    Go Back
                  </button>
                  <button
                    type="button"
                    disabled={wizardBusy}
                    onClick={handleStep2Save}
                    className="rounded-xl bg-[#1D8BF1] py-2.5 text-xs font-semibold text-white"
                  >
                    Next
                  </button>
                </div>
              </div>
            )}

            {wizardStep === 3 && (
              <div className="space-y-4">
                <p className="text-xs font-bold text-slate-800">
                  Create First Recipient / Beneficiary (Optional)
                </p>
                <div className="grid grid-cols-2 gap-3">
                  <div>
                    <label className="block text-xs font-medium text-slate-600">Bank</label>
                    <select
                      value={bBankCode}
                      onChange={(e) => {
                        setBBankCode(e.target.value);
                        setBBankName(e.target.options[e.target.selectedIndex].text);
                      }}
                      className="mt-1.5 w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs"
                    >
                      <option value="057">Zenith Bank PLC</option>
                      <option value="058">GTBank</option>
                      <option value="044">Access Bank</option>
                    </select>
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-slate-600">
                      10-Digit Account
                    </label>
                    <input
                      type="text"
                      maxLength={10}
                      value={bAcct}
                      onChange={(e) => setBAcct(e.target.value.replace(/\D/g, ''))}
                      placeholder="1234567890"
                      className="mt-1.5 w-full rounded-xl border border-slate-200 px-3 py-2 font-mono text-xs"
                    />
                  </div>
                </div>
                <div>
                  <label className="block text-xs font-medium text-slate-600">Recipient Name</label>
                  <input
                    type="text"
                    value={bName}
                    onChange={(e) => setBName(e.target.value)}
                    placeholder="e.g. Mrs. Folake Adeyemi"
                    className="mt-1.5 w-full rounded-xl border border-slate-200 px-3 py-2 text-xs"
                  />
                </div>
                <div className="grid grid-cols-2 gap-3 pt-2">
                  <button
                    type="button"
                    onClick={() => setWizardStep(2)}
                    className="rounded-xl border border-slate-200 py-2.5 text-xs font-semibold text-slate-600"
                  >
                    Go Back
                  </button>
                  <button
                    type="button"
                    disabled={wizardBusy}
                    onClick={handleStep3Save}
                    className="rounded-xl bg-[#1D8BF1] py-2.5 text-xs font-semibold text-white"
                  >
                    Next
                  </button>
                </div>
              </div>
            )}

            {wizardStep === 4 && (
              <div className="space-y-4">
                <p className="text-xs font-bold text-slate-800">Create First Split Rule</p>
                <div>
                  <label className="block text-xs font-medium text-slate-600">Rule Name</label>
                  <input
                    type="text"
                    value={rName}
                    onChange={(e) => setRName(e.target.value)}
                    className="mt-1.5 w-full rounded-xl border border-slate-200 px-3 py-2 text-xs"
                  />
                </div>
                <div className="grid grid-cols-2 gap-3">
                  <div>
                    <label className="block text-xs font-medium text-slate-600">Destination</label>
                    <select
                      value={rDestType}
                      onChange={(e) => setRDestType(e.target.value as any)}
                      className="mt-1.5 w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs"
                    >
                      <option value="WALLET">Savings Wallet</option>
                      <option value="BENEFICIARY">External Beneficiary</option>
                    </select>
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-slate-600">
                      Method &amp; Value
                    </label>
                    <div className="mt-1.5 flex gap-1.5">
                      <select
                        value={rAllocType}
                        onChange={(e) => setRAllocType(e.target.value as any)}
                        className="rounded-xl border border-slate-200 bg-white px-2 py-2 text-xs"
                      >
                        <option value="PERCENTAGE">%</option>
                        <option value="FIXED">₦</option>
                      </select>
                      <input
                        type="number"
                        value={rAllocVal}
                        onChange={(e) => setRAllocVal(e.target.value)}
                        className="w-full rounded-xl border border-slate-200 px-3 py-2 text-xs"
                      />
                    </div>
                  </div>
                </div>
                <button
                  type="button"
                  disabled={wizardBusy}
                  onClick={handleStep4Finish}
                  className="mt-2 w-full rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white hover:bg-[#1674CC]"
                >
                  {wizardBusy ? 'Activating...' : 'Complete Setup & Launch Dashboard'}
                </button>
              </div>
            )}
          </div>
        </div>
      )}
    </CustomerLayout>
  );
};