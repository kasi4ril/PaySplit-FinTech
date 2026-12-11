import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowDownLeft,
  ArrowRight,
  ArrowUpRight,
  Bell,
  Building2,
  Check,
  CheckCircle2,
  ChevronRight,
  Copy,
  Download,
  Eye,
  EyeOff,
  Play,
  Plus,
  Search,
  Sparkles,
  UserCheck,
  Users,
  Wallet as WalletIcon,
  X,
} from 'lucide-react';
import { CustomerLayout } from '../../components/CustomerLayout';
import { useAuth } from '../../context/AuthContext';
import { apiFetch, formatNaira, getStoredToken } from '../../lib/api';

const CASH_FLOW_MONTHS = [
  { label: 'Jun 25', inPct: 68, outPct: 0 },
  { label: 'Jul 25', inPct: 0, outPct: 55 },
  { label: 'Aug 25', inPct: 76, outPct: 38 },
  { label: 'Sep 25', inPct: 52, outPct: 0 },
  { label: 'Oct 25', inPct: 82, outPct: 28, highlight: true },
  { label: 'Nov 25', inPct: 0, outPct: 48 },
  { label: 'Dec 25', inPct: 88, outPct: 0 },
  { label: 'Jan 26', inPct: 58, outPct: 62 },
  { label: 'Feb 26', inPct: 0, outPct: 36 },
];

export const CustomerDashboardPage: React.FC = () => {
  const { user, refreshUser } = useAuth();
  const [dashboard, setDashboard] = useState<any>(null);
  const [wallets, setWallets] = useState<any[]>([]);
  const [beneficiaries, setBeneficiaries] = useState<any[]>([]);
  const [rules, setRules] = useState<any[]>([]);
  const [transactions, setTransactions] = useState<any[]>([]);

  const [hideBalance, setHideBalance] = useState(false);
  const [copied, setCopied] = useState(false);
  const [runningSplit, setRunningSplit] = useState(false);
  const [bannerMsg, setBannerMsg] = useState<string | null>(null);
  const [txFilter, setTxFilter] = useState<'ALL' | 'WALLET' | 'BENEFICIARY'>('ALL');
  const [txSearch, setTxSearch] = useState('');

  // Modals & Drawers matching Screenshots 22-26, 34, 37
  const [accountModalOpen, setAccountModalOpen] = useState(false);
  const [checklistOpen, setChecklistOpen] = useState(false);
  const [wizardOpen, setWizardOpen] = useState(false);
  const [wizardStep, setWizardStep] = useState<1 | 2 | 3 | 4>(1);

  // Wizard fields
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
      const targetId = rDestType === 'WALLET' ? wallets[0]?.id : beneficiaries[0]?.id;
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
  const activeRules = rules.filter((r) => r.status === 'ACTIVE');
  const va = dashboard?.virtual_account;
  const isKycVerified = Boolean(va?.account_number);

  const allocatedEstimateKobo = activeRules.reduce((acc, r) => {
    if (r.allocation_type === 'FIXED') return acc + r.allocation_value;
    return acc + Math.floor((salaryBalKobo * r.allocation_value) / 10000);
  }, 0);

  const allocPctOfSalary =
    salaryBalKobo > 0 ? Math.min(100, Math.round((allocatedEstimateKobo / salaryBalKobo) * 100)) : 0;

  const filteredTxs = transactions.filter((tx) => {
    if (txFilter === 'WALLET' && tx.entry_type !== 'WALLET_ALLOCATION') return false;
    if (txFilter === 'BENEFICIARY' && tx.entry_type !== 'BENEFICIARY_PAYOUT') return false;
    return `${tx.reference} ${tx.description}`.toLowerCase().includes(txSearch.toLowerCase());
  });

  const setupCompletionPct = isKycVerified ? (activeRules.length > 0 ? 100 : 67) : 34;

  return (
    <CustomerLayout virtualAccount={va}>
      {/* Dark Hero Banner with Floating Notification Card (Screenshots 33 & 36) */}
      <div className="mb-6 rounded-3xl bg-gradient-to-r from-[#091221] via-[#0F1E36] to-[#13294B] p-6 text-white shadow-sm sm:p-7">
        {/* Centered Glass Notification Pill */}
        <div className="mx-auto mb-6 max-w-sm rounded-2xl border border-white/10 bg-white/5 p-4 backdrop-blur-md">
          <div className="flex items-center justify-between text-[11px]">
            <span className="inline-flex items-center gap-1.5 text-slate-300">
              <Bell className="h-3.5 w-3.5 text-sky-400" />
              <span>Notification</span>
            </span>
            {isKycVerified ? (
              <Link to="/transactions" className="font-semibold text-[#1D8BF1] hover:underline">
                View &gt;
              </Link>
            ) : (
              <Link to="/kyc" className="font-semibold text-[#1D8BF1] hover:underline">
                View &gt;
              </Link>
            )}
          </div>
          <p className="mt-2 text-xs leading-relaxed text-slate-200">
            {isKycVerified
              ? transactions[0]
                ? `Latest activity: ${transactions[0].description} (${formatNaira(transactions[0].amount_kobo)})`
                : `Your dedicated salary account ${va.account_number} (${va.bank_name}) is active and ready.`
              : 'Welcome to PaySplit! Your next step is to complete KYC verification to unlock automated salary splitting.'}
          </p>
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
              className="inline-flex items-center gap-1.5 rounded-xl border border-white/15 bg-white/10 px-3.5 py-2 text-xs font-semibold text-white hover:bg-white/20"
            >
              <Sparkles className="h-3.5 w-3.5 text-sky-300" />
              <span>Setup Wizard</span>
            </button>

            <button
              type="button"
              onClick={downloadCSV}
              className="inline-flex items-center gap-1.5 rounded-xl border border-white/15 bg-white/10 px-3.5 py-2 text-xs font-semibold text-white hover:bg-white/20"
            >
              <Download className="h-3.5 w-3.5" />
              <span>Export</span>
            </button>

            <Link
              to="/destinations"
              className="inline-flex items-center gap-1.5 rounded-xl bg-[#1D8BF1] px-4 py-2 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC]"
            >
              <Plus className="h-3.5 w-3.5" />
              <span>Create Wallet</span>
            </Link>
          </div>
        </div>
      </div>

      {/* Complete Onboarding Banner when unverified (Screenshot 36) */}
      {!isKycVerified && (
        <div className="mb-6 flex flex-col justify-between gap-4 rounded-2xl border border-sky-200/80 bg-[#F2F8FF] p-4 sm:flex-row sm:items-center sm:px-6">
          <div className="flex items-center gap-3.5">
            <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-sky-100 text-[#1D8BF1]">
              <UserCheck className="h-5 w-5" />
            </div>
            <div>
              <p className="text-xs font-bold text-[#1D8BF1]">Complete Onboarding</p>
              <p className="mt-0.5 text-xs text-slate-600">
                Verify your account to unlock splitting and get a dedicated salary account number.
              </p>
            </div>
          </div>

          <div className="flex items-center gap-2.5">
            <button
              type="button"
              onClick={() => setChecklistOpen(true)}
              className="rounded-xl border border-sky-200 bg-white px-3.5 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
            >
              Checklist ({setupCompletionPct}%)
            </button>
            <Link
              to="/kyc"
              className="inline-flex items-center gap-1.5 rounded-xl bg-[#1D8BF1] px-4 py-2 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC]"
            >
              <span>Complete Onboarding</span>
              <ArrowRight className="h-3.5 w-3.5" />
            </Link>
          </div>
        </div>
      )}

      {bannerMsg && (
        <div className="mb-5 flex items-center justify-between rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-xs font-medium text-emerald-800">
          <span>{bannerMsg}</span>
          <button type="button" onClick={() => setBannerMsg(null)}>
            <X className="h-4 w-4" />
          </button>
        </div>
      )}

      {/* Top Balance + 3 Ice-Blue Metric Cards matching Screenshots 33 & 36 */}
      <div className="mb-6 grid grid-cols-1 gap-4 lg:grid-cols-12">
        {/* Left Salary Account Balance Block */}
        <div className="flex flex-col justify-between rounded-2xl border border-slate-100 bg-white p-5 lg:col-span-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-slate-500">Salary Account Balance</span>
            <button
              type="button"
              disabled={runningSplit || salaryBalKobo <= 0}
              onClick={handleManualSplit}
              className="inline-flex items-center gap-1 rounded-lg bg-[#1D8BF1] px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-[#1674CC] disabled:bg-slate-100 disabled:text-slate-400"
            >
              <Play className="h-3 w-3" />
              <span>{runningSplit ? 'Splitting...' : 'Run Split Now'}</span>
            </button>
          </div>

          <div className="my-3 flex items-center gap-2.5">
            <p className="text-3xl font-extrabold tracking-tight text-slate-900">
              {hideBalance ? '••••••••' : formatNaira(salaryBalKobo)}
            </p>
            <button
              type="button"
              onClick={() => setHideBalance((v) => !v)}
              className="rounded-full p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700"
              aria-label="Toggle balance visibility"
            >
              {hideBalance ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
            </button>
          </div>

          <div className="flex items-center justify-between text-[11px]">
            <span className="font-mono text-slate-500">
              {va?.account_number
                ? `******${va.account_number.slice(-4)} ${user?.first_name || ''} ${user?.last_name || ''}`
                : 'No virtual account yet'}
            </span>
            <button
              type="button"
              onClick={() => setAccountModalOpen(true)}
              className="font-semibold text-[#1D8BF1] hover:underline"
            >
              View Account Details
            </button>
          </div>
        </div>

        {/* Right 3 Ice-Blue KPI Cards */}
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-3 lg:col-span-8">
          <div className="rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-5">
            <div className="flex items-center justify-between text-xs font-medium text-slate-600">
              <span>Split Allocation</span>
              <ChevronRight className="h-4 w-4 text-slate-400" />
            </div>
            <p className="mt-3 text-2xl font-bold text-slate-900">
              {formatNaira(allocatedEstimateKobo)}
            </p>
            <div className="mt-1.5 flex items-center justify-between text-[11px]">
              <span className="text-slate-500">{activeRules.length} rules running</span>
              <span className="font-semibold text-emerald-600">{allocPctOfSalary}% of Salary</span>
            </div>
          </div>

          <div className="rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-5">
            <div className="flex items-center justify-between text-xs font-medium text-slate-600">
              <span>Total in Wallets</span>
              <ChevronRight className="h-4 w-4 text-slate-400" />
            </div>
            <p className="mt-3 text-2xl font-bold text-slate-900">{formatNaira(totalWalletKobo)}</p>
            <div className="mt-1.5 flex items-center justify-between text-[11px]">
              <span className="text-slate-500">Active wallets</span>
              <span className="font-semibold text-slate-700">{wallets.length} Target wallets</span>
            </div>
          </div>

          <div className="rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-5">
            <div className="flex items-center justify-between text-xs font-medium text-slate-600">
              <span>Expected Next Split Run</span>
              <ChevronRight className="h-4 w-4 text-slate-400" />
            </div>
            <p className="mt-3 text-xl font-bold text-slate-900">
              {user?.expected_salary_day ? `${user.expected_salary_day}th of month` : '25th of month'}
            </p>
            <div className="mt-1.5 flex items-center justify-between text-[11px]">
              <span className="text-slate-500">Auto-Trigger</span>
              <span
                className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                  isKycVerified
                    ? 'bg-emerald-50 text-emerald-600'
                    : 'bg-rose-50 text-rose-600'
                }`}
              >
                {isKycVerified ? 'Armed' : 'Unverified'}
              </span>
            </div>
          </div>
        </div>
      </div>

      {/* Middle Row: Diverging Cash Flow Chart + Salary Partition Donut (Screenshots 33 & 36) */}
      <div className="mb-6 grid grid-cols-1 gap-6 lg:grid-cols-12">
        <div className="rounded-2xl border border-slate-200/80 bg-white p-5 lg:col-span-8">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div>
              <p className="text-xs font-medium text-slate-500">
                Salary Allocation &amp; Split Cash Flow
              </p>
              <p className="mt-1 text-2xl font-bold text-slate-900">
                {formatNaira(salaryBalKobo + totalWalletKobo)}
              </p>
            </div>
            <div className="flex items-center gap-4 text-[11px]">
              <span className="inline-flex items-center gap-1.5 text-slate-600">
                <span className="h-2 w-2 rounded-full bg-[#1D8BF1]" /> Wallets
              </span>
              <span className="inline-flex items-center gap-1.5 text-slate-600">
                <span className="h-2 w-2 rounded-full bg-slate-900" /> Beneficiaries
              </span>
            </div>
          </div>

          {/* Diverging Bar Chart */}
          <div className="mt-6 grid grid-cols-9 gap-2 pt-2 text-center">
            {CASH_FLOW_MONTHS.map((m) => (
              <div key={m.label} className="flex flex-col items-center">
                <div className="flex h-20 w-full max-w-[34px] flex-col justify-end">
                  {m.inPct > 0 && (
                    <div
                      style={{ height: `${m.inPct}%` }}
                      className={`w-full rounded-t-lg border-t-2 border-[#1D8BF1] ${
                        m.highlight
                          ? 'bg-[#1D8BF1]'
                          : 'bg-gradient-to-b from-sky-100 to-transparent'
                      }`}
                    />
                  )}
                </div>
                <div className="h-px w-full border-t border-dashed border-slate-200" />
                <div className="flex h-16 w-full max-w-[34px] flex-col justify-start">
                  {m.outPct > 0 && (
                    <div
                      style={{ height: `${m.outPct}%` }}
                      className={`w-full rounded-b-lg border-b-2 border-slate-800 ${
                        m.highlight
                          ? 'bg-slate-900'
                          : 'bg-gradient-to-t from-slate-200/80 to-transparent'
                      }`}
                    />
                  )}
                </div>
                <span className="mt-2 text-[10px] text-slate-400">{m.label}</span>
              </div>
            ))}
          </div>
        </div>

        {/* Right: Salary Partition Ring Card */}
        <div className="flex flex-col justify-between rounded-2xl border border-slate-200/80 bg-white p-5 lg:col-span-4">
          <div className="flex items-center justify-between">
            <h2 className="text-xs font-semibold text-slate-800">Salary Partition</h2>
            <Link to="/split-rules" className="text-xs font-medium text-[#1D8BF1] hover:underline">
              See rules &gt;
            </Link>
          </div>

          <div className="my-4 flex items-center justify-center">
            <div className="relative flex h-36 w-36 items-center justify-center rounded-full border-[10px] border-sky-100">
              <div className="absolute inset-[-10px] rounded-full border-[10px] border-transparent border-t-slate-900 border-l-[#1D8BF1]" />
              <div className="text-center">
                <p className="text-[10px] text-slate-400">Salary Remaining</p>
                <p className="mt-0.5 text-sm font-bold text-slate-900">
                  {formatNaira(salaryBalKobo)}
                </p>
                <p className="text-[10px] font-semibold text-emerald-600">
                  {100 - allocPctOfSalary}% left
                </p>
              </div>
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3 border-t border-slate-100 pt-3 text-xs">
            <div className="border-l-2 border-[#1D8BF1] pl-2.5">
              <p className="font-bold text-slate-900">{formatNaira(totalWalletKobo)}</p>
              <p className="text-[10px] text-slate-400">Wallets</p>
            </div>
            <div className="border-l-2 border-slate-900 pl-2.5">
              <p className="font-bold text-slate-900">{beneficiaries.length} Saved</p>
              <p className="text-[10px] text-slate-400">Beneficiaries</p>
            </div>
          </div>
        </div>
      </div>

      {/* Bottom Row: Recent Activity & Splits + Wallets Card (Screenshots 33 & 36) */}
      <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
        <div className="rounded-2xl border border-slate-200/80 bg-white p-5 lg:col-span-8">
          <div className="mb-4 flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
            <h2 className="text-sm font-semibold text-slate-900">Recent Activity &amp; Splits</h2>
            <div className="flex flex-wrap items-center gap-2">
              <div className="relative">
                <Search className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
                <input
                  type="text"
                  value={txSearch}
                  onChange={(e) => setTxSearch(e.target.value)}
                  placeholder="Search"
                  className="h-8 w-36 rounded-lg border border-slate-200 pr-2.5 pl-8 text-xs focus:border-[#1D8BF1] focus:outline-none"
                />
              </div>
              <div className="inline-flex rounded-lg border border-slate-200 bg-slate-50 p-0.5 text-[11px]">
                {(['ALL', 'WALLET', 'BENEFICIARY'] as const).map((f) => (
                  <button
                    key={f}
                    type="button"
                    onClick={() => setTxFilter(f)}
                    className={`rounded-md px-2 py-1 font-medium ${
                      txFilter === f ? 'bg-white text-slate-900 shadow-2xs' : 'text-slate-500'
                    }`}
                  >
                    {f === 'ALL' ? 'All Transactions' : f === 'WALLET' ? 'Wallets' : 'Beneficiaries'}
                  </button>
                ))}
              </div>
            </div>
          </div>

          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead>
                <tr className="border-b border-slate-100 bg-slate-50/60 text-[11px] text-slate-500">
                  <th className="py-2.5 pr-3 pl-3">Destination | Rule</th>
                  <th className="px-3 py-2.5">Category</th>
                  <th className="px-3 py-2.5">Date</th>
                  <th className="px-3 py-2.5">Status</th>
                  <th className="py-2.5 pr-3 pl-3 text-right">Amount</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {filteredTxs.slice(0, 5).map((tx) => {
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
                      <td className="px-3 py-3">
                        <span className="rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 text-[10px] text-slate-600">
                          {tx.entry_type.replace(/_/g, ' ')}
                        </span>
                      </td>
                      <td className="px-3 py-3 text-slate-500">
                        {new Date(tx.created_at).toLocaleDateString()}
                      </td>
                      <td className="px-3 py-3">
                        <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-[10px] font-semibold text-emerald-600">
                          Success
                        </span>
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
                {filteredTxs.length === 0 && (
                  <tr>
                    <td colSpan={5} className="py-10 text-center">
                      <p className="text-xs font-semibold text-slate-700">No activity yet</p>
                      <p className="mt-0.5 text-[11px] text-slate-400">
                        Activities will be displayed here.
                      </p>
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>

          <div className="mt-3 flex items-center justify-between border-t border-slate-100 pt-3 text-[11px]">
            <span className="text-slate-400">
              Showing {Math.min(5, filteredTxs.length)} of {filteredTxs.length} activity entries
            </span>
            <Link to="/transactions" className="font-medium text-[#1D8BF1] hover:underline">
              View full Ledger &gt;
            </Link>
          </div>
        </div>

        {/* Right: Wallets Summary Card (Screenshots 33 & 36) */}
        <div className="rounded-2xl border border-slate-200/80 bg-white p-5 lg:col-span-4">
          <div className="mb-4 flex items-center justify-between">
            <h2 className="text-sm font-semibold text-slate-900">Wallets</h2>
            <Link to="/destinations" className="text-slate-400 hover:text-slate-700">
              <ChevronRight className="h-4 w-4" />
            </Link>
          </div>

          {wallets.length > 0 ? (
            <div className="space-y-3">
              {wallets.slice(0, 3).map((w, idx) => {
                const bgClasses = [
                  'bg-[#EEFBF3] border-emerald-100',
                  'bg-[#FFF4EE] border-orange-100',
                  'bg-[#F5F0FF] border-purple-100',
                ];
                return (
                  <Link
                    key={w.id}
                    to={`/destinations/wallets/${w.id}`}
                    className={`flex items-center justify-between rounded-xl border p-3.5 ${
                      bgClasses[idx % bgClasses.length]
                    }`}
                  >
                    <div className="flex items-center gap-3">
                      <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-slate-900 text-white">
                        <WalletIcon className="h-4 w-4" />
                      </div>
                      <div>
                        <p className="text-xs font-bold text-slate-900">{w.name}</p>
                        <p className="text-[10px] text-slate-500">{w.category || 'Savings'}</p>
                      </div>
                    </div>
                    <p className="text-xs font-bold text-slate-900">{formatNaira(w.balance_kobo)}</p>
                  </Link>
                );
              })}
            </div>
          ) : (
            <div className="flex flex-col items-center justify-center py-10 text-center">
              <p className="text-xs font-bold text-slate-800">No wallet yet</p>
              <p className="mt-1 max-w-[180px] text-[11px] text-slate-400">
                You have no wallet to display yet. Create a wallet.
              </p>
              <Link
                to="/destinations"
                className="mt-4 rounded-xl bg-[#1D8BF1] px-4 py-2 text-xs font-semibold text-white hover:bg-[#1674CC]"
              >
                Create Wallet
              </Link>
            </div>
          )}
        </div>
      </div>

      {/* Virtual Account Details Modal (Screenshot 34) */}
      {accountModalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4 backdrop-blur-xs">
          <div className="w-full max-w-sm rounded-3xl bg-white p-6 shadow-2xl">
            <div className="flex items-center justify-between">
              <h3 className="text-sm font-bold text-slate-900">Dedicated Salary Account</h3>
              <button
                type="button"
                onClick={() => setAccountModalOpen(false)}
                className="text-slate-400 hover:text-slate-700"
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            <div className="mt-4 rounded-2xl bg-slate-50 p-4">
              <div className="flex items-center justify-between">
                <span className="text-[11px] text-slate-400">Account Number</span>
                {va?.account_number && (
                  <button
                    type="button"
                    onClick={copyAccountNumber}
                    className="inline-flex items-center gap-1 text-xs font-semibold text-emerald-600"
                  >
                    {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                    <span>{copied ? 'Copied' : 'Copy'}</span>
                  </button>
                )}
              </div>
              <p className="mt-1 font-mono text-2xl font-bold text-slate-900">
                {va?.account_number || 'Complete KYC to unlock'}
              </p>

              <p className="mt-3 text-[11px] text-slate-400">Account Name</p>
              <p className="text-xs font-semibold text-slate-800">
                {va?.account_name || `${user?.first_name || ''} ${user?.last_name || ''}`}
              </p>

              <p className="mt-3 text-[11px] text-slate-400">Bank Name</p>
              <p className="text-xs font-semibold text-slate-800">
                {va?.bank_name || 'Providus Bank / PaySplit'}
              </p>
            </div>

            <div className="mt-5">
              {isKycVerified ? (
                <button
                  type="button"
                  onClick={() => setAccountModalOpen(false)}
                  className="w-full rounded-xl bg-[#1D8BF1] py-2.5 text-xs font-semibold text-white"
                >
                  Done
                </button>
              ) : (
                <Link
                  to="/kyc"
                  className="block w-full rounded-xl bg-[#1D8BF1] py-2.5 text-center text-xs font-semibold text-white"
                >
                  Verify KYC Now
                </Link>
              )}
            </div>
          </div>
        </div>
      )}

      {/* Complete Onboarding Checklist Modal (Screenshot 37) */}
      {checklistOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4 backdrop-blur-xs">
          <div className="w-full max-w-sm rounded-3xl bg-white p-6 shadow-2xl">
            <div className="flex items-start justify-between">
              <div>
                <p className="text-[11px] font-medium text-slate-400">Complete Onboarding</p>
                <h3 className="mt-0.5 text-base font-bold text-slate-900">
                  Complete your account setup
                </h3>
                <p className="mt-1 text-[11px] text-slate-500">
                  Verify your account to upgrade to Tier 2, unlock splitting, and get a dedicated
                  account number.
                </p>
              </div>
              <button
                type="button"
                onClick={() => setChecklistOpen(false)}
                className="text-slate-400 hover:text-slate-700"
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            <div className="mt-5 space-y-3">
              <div className="flex items-center justify-between rounded-2xl border border-slate-100 p-3.5">
                <div>
                  <p className="text-xs font-bold text-slate-900">Signup Account</p>
                  <p className="text-[11px] text-slate-400">Create your PaySplit account</p>
                </div>
                <span className="rounded-full bg-emerald-50 px-2.5 py-0.5 text-[10px] font-semibold text-emerald-600">
                  Done
                </span>
              </div>

              <div className="flex items-center justify-between rounded-2xl border border-slate-100 p-3.5">
                <div>
                  <p className="text-xs font-bold text-slate-900">Complete KYC</p>
                  <p className="text-[11px] text-slate-400">Verify using a government-issued ID</p>
                </div>
                {isKycVerified ? (
                  <span className="rounded-full bg-emerald-50 px-2.5 py-0.5 text-[10px] font-semibold text-emerald-600">
                    Done
                  </span>
                ) : (
                  <Link
                    to="/kyc"
                    className="rounded-lg bg-[#1D8BF1] px-3 py-1 text-[11px] font-semibold text-white"
                  >
                    Start
                  </Link>
                )}
              </div>

              <div className="flex items-center justify-between rounded-2xl border border-slate-100 p-3.5">
                <div>
                  <p className="text-xs font-bold text-slate-900">Setup Checklist</p>
                  <p className="text-[11px] text-slate-400">
                    Add salary source and set your first rule
                  </p>
                </div>
                <button
                  type="button"
                  onClick={() => {
                    setChecklistOpen(false);
                    setWizardOpen(true);
                  }}
                  className="rounded-lg bg-[#1D8BF1] px-3 py-1 text-[11px] font-semibold text-white"
                >
                  Start
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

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