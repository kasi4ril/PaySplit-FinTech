import React, { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { ArrowLeft, ChevronRight, Copy, RefreshCw } from 'lucide-react';
import { CustomerLayout } from '../../components/CustomerLayout';
import { apiFetch, formatNaira } from '../../lib/api';

export const BeneficiaryDetailPage: React.FC = () => {
  const { beneficiaryId } = useParams<{ beneficiaryId: string }>();
  const [ben, setBen] = useState<any>(null);
  const [linkedRule, setLinkedRule] = useState<any>(null);
  const [payouts, setPayouts] = useState<any[]>([]);

  useEffect(() => {
    const load = async () => {
      try {
        const [bRes, rRes, txRes] = await Promise.all([
          apiFetch<{ beneficiaries: any[] }>('/api/v1/beneficiaries'),
          apiFetch<{ rules: any[] }>('/api/v1/split-rules'),
          apiFetch<{ transactions: any[] }>('/api/v1/transactions'),
        ]);
        const found = bRes.beneficiaries?.find((b) => b.id === beneficiaryId);
        setBen(found || null);
        const rule = rRes.rules?.find((r) => r.beneficiary_id === beneficiaryId);
        setLinkedRule(rule || null);
        setPayouts(
          (txRes.transactions || []).filter((t) => t.entry_type === 'BENEFICIARY_PAYOUT')
        );
      } catch {
        // ignore
      }
    };
    void load();
  }, [beneficiaryId]);

  const totalPaidKobo = payouts.reduce((acc, p) => acc + p.amount_kobo, 0);

  return (
    <CustomerLayout>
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
          <span className="text-slate-500">{ben?.name || 'Beneficiary'}</span>
        </div>
      </div>

      <div className="rounded-2xl border border-slate-200/80 bg-white p-6">
        <div className="mb-6">
          <Link
            to="/destinations"
            className="inline-flex items-center gap-2 text-base font-bold text-slate-900 hover:text-[#1D8BF1]"
          >
            <ArrowLeft className="h-4 w-4" />
            <span>{ben?.name || 'Beneficiary Details'}</span>
          </Link>
        </div>

        {/* Two-Column Layout matching Screenshot 21 */}
        <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
          {/* Left Column */}
          <div className="space-y-4">
            <div className="rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-5">
              <div className="flex items-center justify-between text-xs font-medium text-slate-600">
                <span>Total Allocated</span>
                <ChevronRight className="h-4 w-4 text-slate-400" />
              </div>
              <p className="mt-3 text-2xl font-bold text-slate-900">
                {formatNaira(totalPaidKobo)}
              </p>
              <p className="mt-1 text-[11px] text-slate-500">Cumulative salary split</p>
            </div>

            <div className="rounded-2xl border border-slate-200/80 p-5">
              <p className="text-xs font-semibold text-slate-800">Linked Rule</p>
              <p className="mt-3 text-[11px] text-slate-400">Allocation Method &amp; Value</p>
              <p className="mt-0.5 text-base font-bold text-slate-900">
                {linkedRule
                  ? linkedRule.allocation_type === 'FIXED'
                    ? formatNaira(linkedRule.allocation_value)
                    : `${(linkedRule.allocation_value / 100).toFixed(1)}%`
                  : 'Not linked'}
              </p>
              <Link
                to="/split-rules"
                className="mt-4 flex w-full items-center justify-center gap-1.5 rounded-xl border border-sky-200 bg-sky-50/50 py-2 text-xs font-semibold text-[#1D8BF1] hover:bg-sky-100/60"
              >
                <RefreshCw className="h-3.5 w-3.5" />
                <span>Reconfigure Rule</span>
              </Link>
            </div>

            <div className="rounded-2xl border border-slate-200/80 p-5">
              <div className="flex items-center justify-between">
                <p className="text-[11px] text-slate-400">Account Number</p>
                <Copy className="h-4 w-4 text-slate-400" />
              </div>
              <p className="mt-1 font-mono text-xl font-bold text-slate-900">
                {ben?.account_number_masked || '******4852'}
              </p>

              <p className="mt-4 text-[11px] text-slate-400">Account Name</p>
              <p className="text-xs font-semibold text-slate-800">{ben?.name || 'Recipient'}</p>

              <p className="mt-3 text-[11px] text-slate-400">Bank Name</p>
              <p className="text-xs font-semibold text-slate-800">{ben?.bank_name || 'Bank'}</p>

              <p className="mt-3 text-[11px] text-slate-400">Category</p>
              <p className="text-xs font-semibold text-slate-800">
                {ben?.category || 'Family Support'}
              </p>

              {ben?.narration && (
                <>
                  <p className="mt-3 text-[11px] text-slate-400">Narration</p>
                  <p className="text-xs text-slate-600">{ben.narration}</p>
                </>
              )}
            </div>
          </div>

          {/* Right Column: Transfer History */}
          <div className="rounded-2xl border border-slate-200/80 p-5 lg:col-span-2">
            <h3 className="mb-4 text-sm font-semibold text-slate-900">Transfer History</h3>
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead>
                  <tr className="border-b border-slate-100 bg-slate-50/60 text-[11px] text-slate-500">
                    <th className="py-3 pr-3 pl-3">Reference</th>
                    <th className="px-3 py-3">Description</th>
                    <th className="px-3 py-3">Date</th>
                    <th className="px-3 py-3">Status</th>
                    <th className="py-3 pr-3 pl-3 text-right">Amount</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {payouts.map((p) => (
                    <tr key={`${p.id}-${p.direction}`}>
                      <td className="py-3 pr-3 pl-3 font-mono text-[11px] text-slate-600">
                        {p.reference}
                      </td>
                      <td className="px-3 py-3 text-slate-800">{p.description}</td>
                      <td className="px-3 py-3 text-slate-500">
                        {new Date(p.created_at).toLocaleDateString()}
                      </td>
                      <td className="px-3 py-3">
                        <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-[10px] font-semibold text-emerald-600">
                          Success
                        </span>
                      </td>
                      <td className="py-3 pr-3 pl-3 text-right font-semibold text-rose-500">
                        -{formatNaira(p.amount_kobo)}
                      </td>
                    </tr>
                  ))}
                  {payouts.length === 0 && (
                    <tr>
                      <td colSpan={5} className="py-8 text-center text-slate-400">
                        No automated transfers dispatched to this beneficiary yet.
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      </div>
    </CustomerLayout>
  );
};