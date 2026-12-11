import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { ArrowDownLeft, ChevronRight, Download, Eye, Search } from 'lucide-react';
import { AdminLayout } from '../../components/AdminLayout';
import { apiFetch, formatNaira } from '../../lib/api';
import { useAuth } from '../../context/AuthContext';

export const AdminOverviewPage: React.FC = () => {
  const { user } = useAuth();
  const [overview, setOverview] = useState<any>(null);
  const [users, setUsers] = useState<any[]>([]);
  const [userSearch, setUserSearch] = useState('');

  useEffect(() => {
    const load = async () => {
      try {
        const [ov, usrRes] = await Promise.all([
          apiFetch('/api/v1/admin/overview'),
          apiFetch<{ users: any[] }>('/api/v1/admin/users'),
        ]);
        setOverview(ov);
        setUsers(usrRes.users || []);
      } catch {
        // ignore
      }
    };
    void load();
  }, []);

  const filtered = users.filter((u) =>
    `${u.first_name} ${u.last_name} ${u.email}`.toLowerCase().includes(userSearch.toLowerCase())
  );

  return (
    <AdminLayout>
      {/* Greeting Header matching Screenshot 13 */}
      <div className="mb-6">
        <h1 className="text-xl font-bold text-slate-900">
          Good Afternoon, {user?.first_name || 'Marcus'}!
        </h1>
        <p className="mt-1 text-xs text-slate-500">
          {new Date().toLocaleDateString('en-US', {
            weekday: 'long',
            month: 'long',
            day: 'numeric',
            year: 'numeric',
          })}
        </p>
      </div>

      {/* 4 Ice-Blue KPI Cards matching Screenshot 13 */}
      <div className="mb-7 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <div className="rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-5">
          <div className="flex items-center justify-between text-xs font-medium text-slate-600">
            <span>Total Users</span>
            <ChevronRight className="h-4 w-4 text-slate-400" />
          </div>
          <p className="mt-4 text-2xl font-bold text-slate-900">{overview?.total_users ?? 0}</p>
          <div className="mt-1 flex items-center justify-between text-[11px]">
            <span className="text-slate-500">Registered Employees</span>
            <Link to="/admin/users" className="font-medium text-[#1D8BF1] hover:underline">
              + Add new user
            </Link>
          </div>
        </div>

        <div className="rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-5">
          <div className="flex items-center justify-between text-xs font-medium text-slate-600">
            <span>Verified Users</span>
            <ChevronRight className="h-4 w-4 text-slate-400" />
          </div>
          <p className="mt-4 text-2xl font-bold text-slate-900">{overview?.verified_users ?? 0}</p>
          <p className="mt-1 text-[11px] text-slate-500">ID verification done</p>
        </div>

        <div className="rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-5">
          <div className="flex items-center justify-between text-xs font-medium text-slate-600">
            <span>Pending Verification</span>
            <ChevronRight className="h-4 w-4 text-slate-400" />
          </div>
          <p className="mt-4 text-2xl font-bold text-slate-900">{overview?.unverified_users ?? 0}</p>
          <p className="mt-1 text-[11px] text-slate-500">Pending verification review</p>
        </div>

        <div className="rounded-2xl border border-sky-100/80 bg-[#F2F8FF] p-5">
          <div className="flex items-center justify-between text-xs font-medium text-slate-600">
            <span>Total Salary Paid</span>
            <ChevronRight className="h-4 w-4 text-slate-400" />
          </div>
          <p className="mt-4 text-2xl font-bold text-slate-900">
            {formatNaira(overview?.total_salary_kobo ?? 0)}
          </p>
          <p className="mt-1 text-[11px] text-slate-500">
            Disbursed to {overview?.verified_users ?? 0} verified employees
          </p>
        </div>
      </div>

      {/* Side-by-Side Tables matching Screenshot 13 */}
      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
        {/* Left: Recent Users */}
        <div className="rounded-2xl border border-slate-200/80 bg-white">
          <div className="flex items-center justify-between border-b border-slate-100 px-5 py-4">
            <h2 className="text-sm font-semibold text-slate-900">Recent Users</h2>
            <div className="relative">
              <Search className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
              <input
                type="text"
                value={userSearch}
                onChange={(e) => setUserSearch(e.target.value)}
                placeholder="Search"
                className="h-8 w-40 rounded-lg border border-slate-200 pr-2.5 pl-8 text-xs focus:border-[#1D8BF1] focus:outline-none"
              />
            </div>
          </div>
          <table className="w-full text-left text-xs">
            <thead>
              <tr className="border-b border-slate-100 bg-slate-50/60 text-[11px] text-slate-500">
                <th className="py-3 pr-3 pl-5">Employee</th>
                <th className="px-3 py-3">Joined</th>
                <th className="px-3 py-3">Verification</th>
                <th className="px-3 py-3">Status</th>
                <th className="py-3 pr-5 pl-3 text-right">Action</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {filtered.slice(0, 7).map((u) => (
                <tr key={u.id} className="hover:bg-slate-50/70">
                  <td className="py-3 pr-3 pl-5">
                    <p className="font-semibold text-slate-900">
                      {u.first_name} {u.last_name}
                    </p>
                    <p className="text-[11px] text-slate-400">{u.email}</p>
                  </td>
                  <td className="px-3 py-3 text-slate-500">
                    {new Date(u.created_at).toLocaleDateString('en-US', {
                      month: 'short',
                      day: 'numeric',
                      year: 'numeric',
                    })}
                  </td>
                  <td className="px-3 py-3 text-slate-600">
                    {u.kyc_status === 'APPROVED' ? 'Verified' : 'Pending'}
                  </td>
                  <td className="px-3 py-3">
                    <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-[10px] font-semibold text-emerald-600">
                      Active
                    </span>
                  </td>
                  <td className="py-3 pr-5 pl-3 text-right">
                    <Link
                      to={`/admin/users/${u.id}`}
                      className="inline-flex rounded p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700"
                    >
                      <Eye className="h-3.5 w-3.5" />
                    </Link>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          <div className="flex items-center justify-between border-t border-slate-100 px-5 py-3 text-[11px]">
            <span className="text-slate-400">Showing {Math.min(7, filtered.length)} entries</span>
            <Link to="/admin/users" className="font-medium text-[#1D8BF1] hover:underline">
              View full list &gt;
            </Link>
          </div>
        </div>

        {/* Right: Recent Salary Payment */}
        <div className="rounded-2xl border border-slate-200/80 bg-white">
          <div className="flex items-center justify-between border-b border-slate-100 px-5 py-4">
            <h2 className="text-sm font-semibold text-slate-900">Recent Salary payment</h2>
            <Link
              to="/admin/users"
              className="rounded-lg bg-[#1D8BF1] px-3 py-1.5 text-[11px] font-semibold text-white hover:bg-[#1674CC]"
            >
              + Simulate Pay-In
            </Link>
          </div>
          <table className="w-full text-left text-xs">
            <thead>
              <tr className="border-b border-slate-100 bg-slate-50/60 text-[11px] text-slate-500">
                <th className="py-3 pr-3 pl-5">Employee</th>
                <th className="px-3 py-3">Status</th>
                <th className="px-3 py-3">Account</th>
                <th className="py-3 pr-5 pl-3 text-right">Action</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {users
                .filter((u) => u.eligible_for_pay_in)
                .slice(0, 7)
                .map((u) => (
                  <tr key={u.id} className="hover:bg-slate-50/70">
                    <td className="py-3 pr-3 pl-5">
                      <div className="flex items-center gap-2">
                        <span className="flex h-6 w-6 items-center justify-center rounded-full bg-sky-50 text-[#1D8BF1]">
                          <ArrowDownLeft className="h-3.5 w-3.5" />
                        </span>
                        <div>
                          <p className="font-semibold text-slate-900">
                            {u.first_name} {u.last_name}
                          </p>
                          <p className="text-[11px] text-slate-400">{u.email}</p>
                        </div>
                      </div>
                    </td>
                    <td className="px-3 py-3">
                      <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-[10px] font-semibold text-emerald-600">
                        Ready
                      </span>
                    </td>
                    <td className="px-3 py-3 font-mono text-[11px] font-semibold text-[#1D8BF1]">
                      {u.account_number}
                    </td>
                    <td className="py-3 pr-5 pl-3 text-right">
                      <Link
                        to="/admin/users"
                        className="inline-flex rounded p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700"
                      >
                        <Download className="h-3.5 w-3.5" />
                      </Link>
                    </td>
                  </tr>
                ))}
            </tbody>
          </table>
          <div className="flex items-center justify-between border-t border-slate-100 px-5 py-3 text-[11px]">
            <span className="text-slate-400">Verified salary recipients</span>
            <Link to="/admin/users" className="font-medium text-[#1D8BF1] hover:underline">
              View full receipt &gt;
            </Link>
          </div>
        </div>
      </div>
    </AdminLayout>
  );
};