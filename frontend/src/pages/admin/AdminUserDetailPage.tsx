import React, { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { ArrowDownLeft, ArrowLeft, Ban, CheckCircle, Wallet as WalletIcon } from 'lucide-react';
import { AdminLayout } from '../../components/AdminLayout';
import { apiFetch, formatNaira } from '../../lib/api';

export const AdminUserDetailPage: React.FC = () => {
  const { userId } = useParams<{ userId: string }>();
  const [detail, setDetail] = useState<any>(null);
  const [busy, setBusy] = useState(false);
  const [simAmountNaira, setSimAmountNaira] = useState('500000');
  const [simBusy, setSimBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);

  const loadDetail = async () => {
    if (!userId) return;
    try {
      const res = await apiFetch<any>(`/api/v1/admin/users/${userId}`);
      setDetail(res);
    } catch (err: any) {
      setMessage(err?.message || 'Unable to load customer details.');
    }
  };

  useEffect(() => {
    void loadDetail();
  }, [userId]);

  const handleSimulatePayIn = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!userId) return;
    const amountKobo = Math.round(Number(simAmountNaira) * 100);
    if (!Number.isFinite(amountKobo) || amountKobo <= 0) {
      setMessage('Enter a valid positive Naira amount.');
      return;
    }

    setSimBusy(true);
    setMessage(null);
    try {
      const exec = await apiFetch<any>('/api/v1/admin/pay-ins', {
        method: 'POST',
        body: JSON.stringify({
          user_id: userId,
          amount_kobo: amountKobo,
        }),
      });
      setMessage(
        `Simulated ${formatNaira(amountKobo)} salary pay-in (${exec.status || 'COMPLETED'}). Allocated: ${formatNaira(exec.allocated_kobo ?? 0)}, Remaining in Salary Account: ${formatNaira(exec.remaining_kobo ?? 0)}.`
      );
      await loadDetail();
    } catch (err: any) {
      setMessage(err?.message || 'Pay-in simulation failed.');
    } finally {
      setSimBusy(false);
    }
  };

  const toggleSuspend = async () => {
    if (!userId || !detail?.user) return;
    setBusy(true);
    setMessage(null);
    const nextSuspended = detail.user.status !== 'SUSPENDED';
    try {
      await apiFetch(`/api/v1/admin/users/${userId}/status`, {
        method: 'PATCH',
        body: JSON.stringify({
          status: nextSuspended ? 'SUSPENDED' : 'ACTIVE',
          reason: nextSuspended ? 'Administrative compliance review' : 'Cleared by administrator',
        }),
      });
      setMessage(`User status updated to ${nextSuspended ? 'SUSPENDED' : 'ACTIVE'}.`);
      await loadDetail();
    } catch (err: any) {
      setMessage(err?.message || 'Unable to update user status.');
    } finally {
      setBusy(false);
    }
  };

  const u = detail?.user;
  const va = detail?.virtual_account;
  const wallets = detail?.wallets || [];
  const rules = detail?.split_rules || [];

  return (
    <AdminLayout>
      <div className="mb-6 flex flex-wrap items-center justify-between gap-4">
        <div>
          <Link
            to="/admin/users"
            className="inline-flex items-center gap-1.5 text-xs font-medium text-slate-500 hover:text-slate-900"
          >
            <ArrowLeft className="h-3.5 w-3.5" />
            <span>Back to Users</span>
          </Link>
          <h1 className="mt-2 text-xl font-bold text-slate-900">
            {u ? `${u.first_name} ${u.last_name}` : 'Customer Profile'}
          </h1>
          <p className="text-xs text-slate-500">{u?.email}</p>
        </div>

        {u && u.role !== 'ADMIN' && (
          <button
            type="button"
            disabled={busy}
            onClick={toggleSuspend}
            className={`inline-flex items-center gap-1.5 rounded-xl px-4 py-2.5 text-xs font-semibold text-white ${
              u.status === 'SUSPENDED'
                ? 'bg-emerald-600 hover:bg-emerald-700'
                : 'bg-rose-600 hover:bg-rose-700'
            }`}
          >
            {u.status === 'SUSPENDED' ? (
              <>
                <CheckCircle className="h-4 w-4" />
                <span>Reactivate Account</span>
              </>
            ) : (
              <>
                <Ban className="h-4 w-4" />
                <span>Suspend Account</span>
              </>
            )}
          </button>
        )}
      </div>

      {message && (
        <div className="mb-5 rounded-xl border border-sky-200 bg-[#F2F8FF] px-4 py-3 text-xs font-medium text-slate-800">
          {message}
        </div>
      )}

      <div className="grid grid-cols-1 gap-5 md:grid-cols-3">
        <div className="rounded-2xl border border-slate-200/80 bg-white p-5">
          <p className="text-xs font-medium text-slate-500">Salary Account Balance</p>
          <p className="mt-2 text-2xl font-bold text-slate-900">
            {formatNaira(detail?.salary_balance_kobo ?? 0)}
          </p>
          <p className="mt-1 text-[11px] text-slate-400">
            {va ? `${va.bank_name} • ${va.account_number}` : 'No virtual account provisioned'}
          </p>
        </div>

        <div className="rounded-2xl border border-slate-200/80 bg-white p-5">
          <p className="text-xs font-medium text-slate-500">KYC &amp; Standing</p>
          <p className="mt-2 text-2xl font-bold text-slate-900">
            {detail?.kyc_status || 'NOT_STARTED'}
          </p>
          <p className="mt-1 text-[11px] text-slate-400">
            Email Verified: {u?.email_verified ? 'Yes' : 'No'} • Payday:{' '}
            {u?.expected_salary_day ? `${u.expected_salary_day}th` : 'Not set'}
          </p>
        </div>

        <div className="rounded-2xl border border-slate-200/80 bg-white p-5">
          <p className="text-xs font-medium text-slate-500">Configured Rules &amp; Wallets</p>
          <p className="mt-2 text-2xl font-bold text-slate-900">
            {rules.length} Rules / {wallets.length} Wallets
          </p>
          <p className="mt-1 text-[11px] text-slate-400">Automated salary partition configuration</p>
        </div>
      </div>

      <div className="mt-6 rounded-2xl border border-slate-200/80 bg-white p-5">
        <h2 className="text-sm font-bold text-slate-900">Simulate Salary Pay-In</h2>
        <p className="mt-1 text-xs text-slate-500">
          Credits the customer&apos;s salary virtual account and runs active split rules automatically.
        </p>
        <form onSubmit={handleSimulatePayIn} className="mt-4 flex flex-wrap items-end gap-3">
          <div>
            <label className="block text-[11px] font-semibold text-slate-600">
              Amount (NGN ₦)
            </label>
            <input
              type="number"
              min="1"
              step="0.01"
              value={simAmountNaira}
              onChange={(e) => setSimAmountNaira(e.target.value)}
              className="mt-1 h-10 w-56 rounded-xl border border-slate-200 px-3 text-xs font-semibold text-slate-900 focus:border-[#1D8BF1] focus:outline-none"
              required
            />
          </div>
          <button
            type="submit"
            disabled={simBusy}
            className="inline-flex h-10 items-center gap-1.5 rounded-xl bg-[#1D8BF1] px-4 text-xs font-semibold text-white hover:bg-[#1674CC] disabled:opacity-50"
          >
            <ArrowDownLeft className="h-4 w-4" />
            <span>{simBusy ? 'Simulating...' : 'Simulate Pay-In'}</span>
          </button>
        </form>
      </div>

      <div className="mt-6 rounded-2xl border border-slate-200/80 bg-white p-5">
        <h2 className="mb-4 text-sm font-bold text-slate-900">Customer Savings Wallets</h2>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
          {wallets.map((w: any) => (
            <div
              key={w.id}
              className="flex items-center justify-between rounded-xl border border-slate-100 bg-slate-50/70 p-4"
            >
              <div className="flex items-center gap-3">
                <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-[#1D8BF1] text-white">
                  <WalletIcon className="h-4 w-4" />
                </div>
                <div>
                  <p className="text-xs font-bold text-slate-900">{w.name}</p>
                  <p className="text-[11px] text-slate-400">{w.category || 'Savings'}</p>
                </div>
              </div>
              <p className="text-xs font-bold text-slate-900">{formatNaira(w.balance_kobo)}</p>
            </div>
          ))}
          {wallets.length === 0 && (
            <p className="text-xs text-slate-400">This customer has not created any wallets yet.</p>
          )}
        </div>
      </div>
    </AdminLayout>
  );
};