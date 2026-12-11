import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  Building2,
  PauseCircle,
  PlayCircle,
  Plus,
  Search,
  Wallet as WalletIcon,
  X,
} from 'lucide-react';
import { CustomerLayout } from '../../components/CustomerLayout';
import { apiFetch, formatNaira } from '../../lib/api';

const SEGMENT_COLORS = [
  '#1D8BF1',
  '#10B981',
  '#1E293B',
  '#0D9488',
  '#1E3A8A',
  '#6366F1',
  '#0284C7',
];

export const SplitRulesPage: React.FC = () => {
  const [rules, setRules] = useState<any[]>([]);
  const [wallets, setWallets] = useState<any[]>([]);
  const [beneficiaries, setBeneficiaries] = useState<any[]>([]);
  const [salaryBalKobo, setSalaryBalKobo] = useState<number>(85000000);
  const [statusFilter, setStatusFilter] = useState<'ALL' | 'ACTIVE' | 'PAUSED'>('ALL');
  const [search, setSearch] = useState('');

  // Modal state matching Screenshot 9 right panel
  const [showModal, setShowModal] = useState(false);
  const [ruleName, setRuleName] = useState('');
  const [priority, setPriority] = useState(1);
  const [destType, setDestType] = useState<'WALLET' | 'BENEFICIARY'>('WALLET');
  const [destId, setDestId] = useState('');
  const [allocType, setAllocType] = useState<'FIXED' | 'PERCENTAGE'>('FIXED');
  const [allocInput, setAllocInput] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadAll = async () => {
    try {
      const [rRes, wRes, bRes, dashRes] = await Promise.all([
        apiFetch<{ rules: any[] }>('/api/v1/split-rules'),
        apiFetch<{ wallets: any[] }>('/api/v1/wallets'),
        apiFetch<{ beneficiaries: any[] }>('/api/v1/beneficiaries'),
        apiFetch<any>('/api/v1/dashboard'),
      ]);
      setRules(rRes.rules || []);
      setWallets(wRes.wallets || []);
      setBeneficiaries(bRes.beneficiaries || []);
      if (dashRes?.salary_balance_kobo > 0) {
        setSalaryBalKobo(dashRes.salary_balance_kobo);
      }
      if (!destId && wRes.wallets?.length) {
        setDestId(wRes.wallets[0].id);
      }
    } catch {
      // ignore
    }
  };

  useEffect(() => {
    void loadAll();
  }, []);

  const handleCreateRule = async (e: React.FormEvent) => {
    e.preventDefault();
    setSubmitting(true);
    setError(null);
    try {
      const numericVal = parseFloat(allocInput);
      const allocation_value =
        allocType === 'FIXED' ? Math.round(numericVal * 100) : Math.round(numericVal * 100);

      await apiFetch('/api/v1/split-rules', {
        method: 'POST',
        body: JSON.stringify({
          name: ruleName,
          destination_type: destType,
          destination_id: destId,
          allocation_type: allocType,
          allocation_value,
          priority: Number(priority),
          activate: true,
        }),
      });
      setShowModal(false);
      setRuleName('');
      setAllocInput('');
      await loadAll();
    } catch (err: any) {
      setError(err?.message || 'Failed to create split rule');
    } finally {
      setSubmitting(false);
    }
  };

  const toggleRuleStatus = async (rule: any) => {
    const nextStatus = rule.status === 'ACTIVE' ? 'PAUSED' : 'ACTIVE';
    try {
      await apiFetch(`/api/v1/split-rules/${rule.id}/status`, {
        method: 'PATCH',
        body: JSON.stringify({ status: nextStatus }),
      });
      await loadAll();
    } catch {
      // ignore
    }
  };

  // Compute segmented bar preview against current salary balance
  const activeRules = rules.filter((r) => r.status === 'ACTIVE');
  const computedSegments = activeRules.map((r, idx) => {
    const kobo =
      r.allocation_type === 'FIXED'
        ? r.allocation_value
        : Math.floor((salaryBalKobo * r.allocation_value) / 10000);
    return {
      id: r.id,
      name: r.name,
      kobo,
      color: SEGMENT_COLORS[idx % SEGMENT_COLORS.length],
    };
  });

  const totalAllocatedKobo = computedSegments.reduce((acc, s) => acc + s.kobo, 0);
  const remainingKobo = Math.max(0, salaryBalKobo - totalAllocatedKobo);
  const pctAllocated =
    salaryBalKobo > 0 ? Math.min(100, Math.round((totalAllocatedKobo / salaryBalKobo) * 100)) : 0;

  const filteredRules = rules.filter((r) => {
    if (statusFilter !== 'ALL' && r.status !== statusFilter) return false;
    return r.name.toLowerCase().includes(search.toLowerCase());
  });

  return (
    <CustomerLayout>
      {/* Header matching Screenshot 9 */}
      <div className="mb-6 flex flex-col justify-between gap-4 sm:flex-row sm:items-center">
        <div>
          <h1 className="text-xl font-bold text-slate-900">Split Rules</h1>
          <div className="mt-1 flex items-center gap-1.5 text-xs">
            <Link to="/dashboard" className="font-medium text-[#1D8BF1] hover:underline">
              Dashboard
            </Link>
            <span className="text-slate-400">/</span>
            <span className="text-slate-500">Split Rules</span>
          </div>
        </div>

        <button
          type="button"
          onClick={() => {
            setDestType('WALLET');
            setDestId(wallets[0]?.id || '');
            setShowModal(true);
          }}
          className="inline-flex items-center gap-2 rounded-xl bg-[#1D8BF1] px-4 py-2.5 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC]"
        >
          <Plus className="h-4 w-4" />
          <span>Add New Rule</span>
        </button>
      </div>

      {/* Ice-Blue Monthly Salary Allocation Card with Multi-Segment Progress Bar (Screenshot 9) */}
      <div className="mb-7 rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-6">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div>
            <p className="text-xs font-medium text-slate-500">Monthly Salary Allocation</p>
            <p className="mt-1 text-2xl font-bold text-slate-900">{formatNaira(salaryBalKobo)}</p>
          </div>
          <div className="flex gap-8">
            <div>
              <p className="text-xs text-slate-500">Total Allocated</p>
              <p className="mt-1 text-base font-bold text-slate-900">
                {formatNaira(totalAllocatedKobo)}
              </p>
            </div>
            <div>
              <p className="text-xs text-slate-500">Salary Amount Remaining</p>
              <p className="mt-1 text-base font-bold text-emerald-600">
                {formatNaira(remainingKobo)}
              </p>
            </div>
          </div>
        </div>

        <div className="mt-5">
          <div className="mb-2 flex items-center justify-between text-xs">
            <span className="font-semibold text-slate-700">
              Allocation Progress <span className="text-slate-900">{pctAllocated}% of Salary</span>
            </span>
            <span className="text-slate-500">{formatNaira(remainingKobo)} unallocated</span>
          </div>

          {/* Multi-color Segmented Progress Bar */}
          <div className="flex h-3 w-full overflow-hidden rounded-full bg-slate-200/80">
            {computedSegments.map((seg) => {
              const widthPct =
                salaryBalKobo > 0 ? Math.min(100, (seg.kobo / salaryBalKobo) * 100) : 0;
              return (
                <div
                  key={seg.id}
                  style={{ width: `${widthPct}%`, backgroundColor: seg.color }}
                  title={`${seg.name}: ${formatNaira(seg.kobo)}`}
                  className="h-full transition-all"
                />
              );
            })}
          </div>

          {/* Color Legend Dots */}
          <div className="mt-3 flex flex-wrap items-center gap-4 text-[11px] text-slate-600">
            {computedSegments.map((seg) => (
              <span key={seg.id} className="inline-flex items-center gap-1.5">
                <span
                  className="h-2.5 w-2.5 rounded-full"
                  style={{ backgroundColor: seg.color }}
                />
                {seg.name}
              </span>
            ))}
            <span className="inline-flex items-center gap-1.5 text-slate-400">
              <span className="h-2.5 w-2.5 rounded-full bg-slate-300" />
              Spend Balance
            </span>
          </div>
        </div>
      </div>

      {/* All Salary Rules Table */}
      <div className="rounded-2xl border border-slate-200/80 bg-white">
        <div className="flex flex-col justify-between gap-3 border-b border-slate-100 px-6 py-4 sm:flex-row sm:items-center">
          <h2 className="text-sm font-semibold text-slate-900">All Salary Rules</h2>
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
              {(['ALL', 'ACTIVE', 'PAUSED'] as const).map((st) => (
                <button
                  key={st}
                  type="button"
                  onClick={() => setStatusFilter(st)}
                  className={`rounded-md px-2.5 py-1 font-medium capitalize ${
                    statusFilter === st ? 'bg-white text-slate-900 shadow-2xs' : 'text-slate-500'
                  }`}
                >
                  {st.toLowerCase()}
                </button>
              ))}
            </div>
          </div>
        </div>

        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead>
              <tr className="border-b border-slate-100 bg-slate-50/60 text-[11px] text-slate-500">
                <th className="py-3.5 pr-4 pl-6">Priority &amp; Rule Name</th>
                <th className="px-4 py-3.5">Destination</th>
                <th className="px-4 py-3.5">Pattern</th>
                <th className="px-4 py-3.5">Status</th>
                <th className="py-3.5 pr-6 pl-4 text-right">Action</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {filteredRules.map((rule) => {
                const destLabel =
                  rule.destination_type === 'WALLET'
                    ? wallets.find((w) => w.id === rule.wallet_id)?.name || 'Savings Wallet'
                    : beneficiaries.find((b) => b.id === rule.beneficiary_id)?.name ||
                      'External Beneficiary';
                const patternLabel =
                  rule.allocation_type === 'FIXED'
                    ? formatNaira(rule.allocation_value)
                    : `${(rule.allocation_value / 100).toFixed(1)}%`;

                return (
                  <tr key={rule.id} className="hover:bg-slate-50/70">
                    <td className="py-3.5 pr-4 pl-6 font-semibold text-slate-900">
                      <span className="mr-2 inline-flex h-5 w-5 items-center justify-center rounded-full bg-slate-100 text-[10px] font-bold text-slate-700">
                        {rule.priority}
                      </span>
                      {rule.name}
                    </td>
                    <td className="px-4 py-3.5 text-slate-600">
                      {destLabel} ({rule.destination_type === 'WALLET' ? 'Wallet' : 'Beneficiary'})
                    </td>
                    <td className="px-4 py-3.5 font-medium text-slate-800">{patternLabel}</td>
                    <td className="px-4 py-3.5">
                      <span
                        className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                          rule.status === 'ACTIVE'
                            ? 'bg-emerald-50 text-emerald-600'
                            : 'bg-amber-50 text-amber-600'
                        }`}
                      >
                        {rule.status}
                      </span>
                    </td>
                    <td className="py-3.5 pr-6 pl-4 text-right">
                      <button
                        type="button"
                        onClick={() => toggleRuleStatus(rule)}
                        title={rule.status === 'ACTIVE' ? 'Pause rule' : 'Activate rule'}
                        className="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1 text-[11px] font-medium text-slate-600 hover:bg-slate-50"
                      >
                        {rule.status === 'ACTIVE' ? (
                          <>
                            <PauseCircle className="h-3.5 w-3.5 text-amber-500" /> Pause
                          </>
                        ) : (
                          <>
                            <PlayCircle className="h-3.5 w-3.5 text-emerald-600" /> Activate
                          </>
                        )}
                      </button>
                    </td>
                  </tr>
                );
              })}
              {filteredRules.length === 0 && (
                <tr>
                  <td colSpan={5} className="py-10 text-center text-slate-400">
                    No split rules configured yet. Click &ldquo;+ Add New Rule&rdquo; to automate your salary.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </div>

      {/* Create Split Rule Modal matching Screenshot 9 Right Panel */}
      {showModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4 backdrop-blur-xs">
          <div className="w-full max-w-lg rounded-2xl bg-white p-6 shadow-2xl">
            <div className="flex items-start justify-between">
              <div>
                <h3 className="text-base font-bold text-slate-900">Create Split Rule</h3>
                <p className="mt-0.5 text-xs text-slate-500">
                  Configure automatic distribution of incoming funds according to priority.
                </p>
              </div>
              <button
                type="button"
                onClick={() => setShowModal(false)}
                className="text-slate-400 hover:text-slate-700"
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            {error && (
              <div className="mt-4 rounded-xl bg-rose-50 px-3.5 py-2.5 text-xs text-rose-700">
                {error}
              </div>
            )}

            <form onSubmit={handleCreateRule} className="mt-5 space-y-4">
              <div className="grid grid-cols-3 gap-3">
                <div className="col-span-2">
                  <label className="block text-xs font-medium text-slate-700">Rule Name *</label>
                  <input
                    type="text"
                    required
                    value={ruleName}
                    onChange={(e) => setRuleName(e.target.value)}
                    placeholder="e.g. Mother Monthly Allowance"
                    className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs focus:border-[#1D8BF1] focus:outline-none"
                  />
                </div>
                <div>
                  <label className="block text-xs font-medium text-slate-700">Priority</label>
                  <input
                    type="number"
                    min="1"
                    max="50"
                    value={priority}
                    onChange={(e) => setPriority(Number(e.target.value))}
                    className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs focus:border-[#1D8BF1] focus:outline-none"
                  />
                </div>
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-700">Destination Type *</label>
                <div className="mt-1.5 grid grid-cols-2 gap-3">
                  <button
                    type="button"
                    onClick={() => {
                      setDestType('WALLET');
                      setDestId(wallets[0]?.id || '');
                    }}
                    className={`flex items-start gap-2.5 rounded-xl border p-3 text-left transition ${
                      destType === 'WALLET'
                        ? 'border-slate-900 bg-slate-50/70'
                        : 'border-slate-200 hover:bg-slate-50'
                    }`}
                  >
                    <WalletIcon className="mt-0.5 h-4 w-4 text-slate-800" />
                    <div>
                      <p className="text-xs font-semibold text-slate-900">Move to Wallet</p>
                      <p className="text-[10px] text-slate-400">Internal goal vault</p>
                    </div>
                  </button>

                  <button
                    type="button"
                    onClick={() => {
                      setDestType('BENEFICIARY');
                      setDestId(beneficiaries[0]?.id || '');
                    }}
                    className={`flex items-start gap-2.5 rounded-xl border p-3 text-left transition ${
                      destType === 'BENEFICIARY'
                        ? 'border-slate-900 bg-slate-50/70'
                        : 'border-slate-200 hover:bg-slate-50'
                    }`}
                  >
                    <Building2 className="mt-0.5 h-4 w-4 text-slate-800" />
                    <div>
                      <p className="text-xs font-semibold text-slate-900">Send to Beneficiary</p>
                      <p className="text-[10px] text-slate-400">External bank payout</p>
                    </div>
                  </button>
                </div>
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-700">
                  {destType === 'WALLET' ? 'Select Wallet *' : 'Select Beneficiary *'}
                </label>
                <select
                  required
                  value={destId}
                  onChange={(e) => setDestId(e.target.value)}
                  className="mt-1.5 w-full rounded-xl border border-slate-200 bg-white px-3.5 py-2.5 text-xs focus:border-[#1D8BF1] focus:outline-none"
                >
                  <option value="">-- Choose destination --</option>
                  {destType === 'WALLET'
                    ? wallets.map((w) => (
                        <option key={w.id} value={w.id}>
                          {w.name} ({formatNaira(w.balance_kobo)})
                        </option>
                      ))
                    : beneficiaries.map((b) => (
                        <option key={b.id} value={b.id}>
                          {b.name} — {b.bank_name} ({b.account_number_masked})
                        </option>
                      ))}
                </select>
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-700">
                  Allocation Method &amp; Value *
                </label>
                <div className="mt-1.5 mb-2 inline-flex rounded-lg border border-slate-200 bg-slate-50 p-0.5 text-[11px]">
                  <button
                    type="button"
                    onClick={() => setAllocType('FIXED')}
                    className={`rounded-md px-3 py-1 font-medium ${
                      allocType === 'FIXED' ? 'bg-white text-slate-900 shadow-2xs' : 'text-slate-500'
                    }`}
                  >
                    Fix Amount (₦)
                  </button>
                  <button
                    type="button"
                    onClick={() => setAllocType('PERCENTAGE')}
                    className={`rounded-md px-3 py-1 font-medium ${
                      allocType === 'PERCENTAGE'
                        ? 'bg-white text-slate-900 shadow-2xs'
                        : 'text-slate-500'
                    }`}
                  >
                    Percentage (%)
                  </button>
                </div>
                <input
                  type="number"
                  step="any"
                  min="0.01"
                  required
                  value={allocInput}
                  onChange={(e) => setAllocInput(e.target.value)}
                  placeholder={allocType === 'FIXED' ? 'e.g. 100000' : 'e.g. 10'}
                  className="w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs focus:border-[#1D8BF1] focus:outline-none"
                />
              </div>

              <button
                type="submit"
                disabled={submitting}
                className="w-full rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC] disabled:opacity-50"
              >
                {submitting ? 'Activating Rule...' : 'Activate Split Rule'}
              </button>
            </form>
          </div>
        </div>
      )}
    </CustomerLayout>
  );
};