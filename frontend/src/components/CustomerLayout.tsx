import React, { useState } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { Bell, Check, CheckCircle2, Copy, LogOut, Search, X } from 'lucide-react';
import { useAuth } from '../context/AuthContext';

interface CustomerLayoutProps {
  children: React.ReactNode;
  virtualAccount?: {
    account_number: string;
    account_name: string;
    bank_name: string;
  } | null;
}

export const CustomerLayout: React.FC<CustomerLayoutProps> = ({ children, virtualAccount }) => {
  const { user, logout } = useAuth();
  const location = useLocation();
  const [profileOpen, setProfileOpen] = useState(false);
  const [confirmLogout, setConfirmLogout] = useState(false);
  const [copied, setCopied] = useState(false);

  const navItems = [
    { label: 'Dashboard', to: '/dashboard' },
    { label: 'Transactions', to: '/transactions' },
    { label: 'Destination', to: '/destinations' },
    { label: 'Split Rules', to: '/split-rules' },
  ];

  const handleCopy = () => {
    const acct = virtualAccount?.account_number;
    if (!acct) return;
    void navigator.clipboard.writeText(acct);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <div className="min-h-screen bg-white text-slate-900">
      <header className="sticky top-0 z-30 border-b border-slate-100 bg-white/95 backdrop-blur">
        <div className="mx-auto flex h-16 max-w-7xl items-center justify-between px-4 sm:px-8">
          <Link to="/dashboard" className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-full bg-[#1D8BF1] text-white shadow-xs">
              <CheckCircle2 className="h-4.5 w-4.5 stroke-[2.5]" />
            </div>
            <span className="text-base font-bold tracking-tight text-slate-900">PaySplit</span>
          </Link>

          <nav className="flex h-full items-center gap-7">
            {navItems.map((item) => {
              const active =
                location.pathname === item.to ||
                (item.to === '/dashboard' && location.pathname.startsWith('/kyc'));
              return (
                <Link
                  key={item.to}
                  to={item.to}
                  className={`relative flex h-full items-center text-sm font-medium transition-colors ${
                    active ? 'text-[#1D8BF1]' : 'text-slate-500 hover:text-slate-800'
                  }`}
                >
                  {item.label}
                  {active && (
                    <span className="absolute right-0 bottom-0 left-0 h-0.5 rounded-t bg-[#1D8BF1]" />
                  )}
                </Link>
              );
            })}
          </nav>

          <div className="relative flex items-center gap-2.5">
            <button
              type="button"
              aria-label="Search"
              className="flex h-9 w-9 items-center justify-center rounded-lg border border-slate-200 text-slate-500 hover:bg-slate-50"
            >
              <Search className="h-4 w-4" />
            </button>
            <button
              type="button"
              aria-label="Notifications"
              className="flex h-9 w-9 items-center justify-center rounded-lg border border-slate-200 text-slate-500 hover:bg-slate-50"
            >
              <Bell className="h-4 w-4" />
            </button>
            <button
              type="button"
              onClick={() => setProfileOpen((v) => !v)}
              className="flex items-center gap-2 rounded-full border border-slate-200 bg-white py-1 pr-3 pl-1.5 hover:bg-slate-50"
            >
              <div className="flex h-6 w-6 items-center justify-center rounded-full bg-[#1D8BF1] text-[11px] font-semibold text-white">
                {(user?.first_name?.[0] || 'P').toUpperCase()}
              </div>
              <span className="text-xs font-medium text-slate-700">{user?.first_name || 'Paul'}</span>
            </button>

            {/* Account Popover Card matching Screenshot 34 */}
            {profileOpen && (
              <div className="absolute top-12 right-0 z-50 w-72 rounded-2xl border border-slate-200/90 bg-white p-5 shadow-xl">
                <div className="flex items-start justify-between">
                  <div className="flex items-center gap-2.5">
                    <div className="flex h-9 w-9 items-center justify-center rounded-full bg-slate-900 text-xs font-bold text-white">
                      {(user?.first_name?.[0] || 'P').toUpperCase()}
                      {(user?.last_name?.[0] || 'C').toUpperCase()}
                    </div>
                    <div>
                      <p className="text-xs font-bold text-slate-900">
                        {user?.first_name} {user?.last_name}
                      </p>
                      <p className="text-[10px] text-slate-400">
                        {virtualAccount ? 'Tier 2 • Verified' : 'Tier 1 • Unverified'}
                      </p>
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={() => setProfileOpen(false)}
                    className="text-slate-400 hover:text-slate-600"
                  >
                    <X className="h-4 w-4" />
                  </button>
                </div>

                <div className="mt-4 rounded-xl bg-slate-50 p-3.5">
                  <div className="flex items-center justify-between">
                    <span className="text-[10px] text-slate-400">Account Number</span>
                    {virtualAccount?.account_number && (
                      <button
                        type="button"
                        onClick={handleCopy}
                        className="text-emerald-600 hover:text-emerald-700"
                        title="Copy account number"
                      >
                        {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                      </button>
                    )}
                  </div>
                  <p className="mt-0.5 font-mono text-base font-bold text-slate-900">
                    {virtualAccount?.account_number || 'Pending KYC'}
                  </p>
                  <p className="mt-2.5 text-[10px] text-slate-400">Account Name</p>
                  <p className="text-xs font-semibold text-slate-800">
                    {virtualAccount?.account_name || `${user?.first_name || ''} ${user?.last_name || ''}`}
                  </p>
                  <p className="mt-2 text-[10px] text-slate-400">Bank Name</p>
                  <p className="text-xs font-semibold text-slate-800">
                    {virtualAccount?.bank_name || 'Providus Bank / PaySplit'}
                  </p>
                </div>

                <div className="mt-4 grid grid-cols-2 gap-2.5">
                  <button
                    type="button"
                    onClick={() => {
                      setProfileOpen(false);
                      setConfirmLogout(true);
                    }}
                    className="rounded-xl border border-slate-200 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                  >
                    Log Out
                  </button>
                  <Link
                    to="/kyc"
                    onClick={() => setProfileOpen(false)}
                    className="rounded-xl bg-[#1D8BF1] py-2 text-center text-xs font-semibold text-white hover:bg-[#1674CC]"
                  >
                    {virtualAccount ? 'KYC Status' : 'Verify KYC'}
                  </Link>
                </div>
              </div>
            )}
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-7xl px-4 py-7 sm:px-8">{children}</main>

      {/* Sign out Confirmation Modal matching Screenshot 35 */}
      {confirmLogout && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4 backdrop-blur-xs">
          <div className="w-full max-w-sm rounded-2xl bg-white p-6 shadow-2xl">
            <h3 className="text-sm font-bold text-slate-900">Sign out of PaySplit?</h3>
            <p className="mt-1.5 text-xs text-slate-500">
              If you sign out, you&apos;ll need to sign in again to access your account.
            </p>
            <div className="mt-5 grid grid-cols-2 gap-3">
              <button
                type="button"
                onClick={() => setConfirmLogout(false)}
                className="rounded-xl border border-slate-200 py-2.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
              >
                Cancel
              </button>
              <button
                type="button"
                onClick={logout}
                className="inline-flex items-center justify-center gap-1.5 rounded-xl bg-[#1D8BF1] py-2.5 text-xs font-semibold text-white hover:bg-[#1674CC]"
              >
                <LogOut className="h-3.5 w-3.5" />
                <span>Sign out</span>
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};