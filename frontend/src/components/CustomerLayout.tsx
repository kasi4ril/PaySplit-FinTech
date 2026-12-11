import React from 'react';
import { Link, useLocation } from 'react-router-dom';
import { Bell, CheckCircle2, LogOut, Search } from 'lucide-react';
import { useAuth } from '../context/AuthContext';

export const CustomerLayout: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { user, logout } = useAuth();
  const location = useLocation();

  const navItems = [
    { label: 'Dashboard', to: '/dashboard' },
    { label: 'Transactions', to: '/transactions' },
    { label: 'Destination', to: '/destinations' },
    { label: 'Split Rules', to: '/split-rules' },
  ];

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
                (item.to === '/dashboard' && location.pathname.startsWith('/analytics'));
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

          <div className="flex items-center gap-2.5">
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
            <Link
              to="/settings"
              className="flex items-center gap-2 rounded-full border border-slate-200 bg-white py-1 pr-3 pl-1.5 hover:bg-slate-50"
            >
              <div className="flex h-6 w-6 items-center justify-center rounded-full bg-[#1D8BF1] text-[11px] font-semibold text-white">
                {(user?.first_name?.[0] || 'P').toUpperCase()}
              </div>
              <span className="text-xs font-medium text-slate-700">{user?.first_name || 'Paul'}</span>
            </Link>
            <button
              type="button"
              onClick={logout}
              title="Sign out"
              className="ml-1 flex h-9 w-9 items-center justify-center rounded-lg text-slate-400 hover:bg-rose-50 hover:text-rose-600"
            >
              <LogOut className="h-4 w-4" />
            </button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-7xl px-4 py-7 sm:px-8">{children}</main>
    </div>
  );
};