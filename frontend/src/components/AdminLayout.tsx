import React from 'react';
import { Link, useLocation } from 'react-router-dom';
import {
  CheckCircle2,
  LayoutDashboard,
  LogOut,
  Search,
  Settings,
  Users,
} from 'lucide-react';
import { useAuth } from '../context/AuthContext';

export const AdminLayout: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { user, logout } = useAuth();
  const location = useLocation();

  const navItems = [
    { label: 'Overview', to: '/admin/overview', icon: LayoutDashboard },
    { label: 'Manage Users', to: '/admin/users', icon: Users },
    { label: 'System Settings', to: '/admin/settings', icon: Settings },
  ];

  return (
    <div className="flex min-h-screen bg-slate-50/70 text-slate-900">
      {/* Left Sidebar */}
      <aside className="hidden w-64 flex-col justify-between border-r border-slate-200/80 bg-white p-5 md:flex">
        <div>
          <Link to="/admin/overview" className="flex items-center gap-2.5 px-2 py-1">
            <div className="flex h-8 w-8 items-center justify-center rounded-full bg-[#1D8BF1] text-white">
              <CheckCircle2 className="h-4.5 w-4.5 stroke-[2.5]" />
            </div>
            <div>
              <span className="text-base font-bold tracking-tight text-slate-900">PaySplit</span>
              <span className="ml-1.5 rounded bg-slate-900 px-1.5 py-0.5 text-[10px] font-semibold text-white">
                ADMIN
              </span>
            </div>
          </Link>

          <nav className="mt-8 space-y-1.5">
            {navItems.map((item) => {
              const Icon = item.icon;
              const active =
                location.pathname === item.to ||
                (item.to === '/admin/users' && location.pathname.startsWith('/admin/users/'));
              return (
                <Link
                  key={item.to}
                  to={item.to}
                  className={`flex items-center gap-3 rounded-xl px-3.5 py-2.5 text-xs font-semibold transition-colors ${
                    active
                      ? 'bg-[#F2F8FF] text-[#1D8BF1]'
                      : 'text-slate-600 hover:bg-slate-50 hover:text-slate-900'
                  }`}
                >
                  <Icon className="h-4 w-4" />
                  <span>{item.label}</span>
                </Link>
              );
            })}
          </nav>
        </div>

        <div className="border-t border-slate-100 pt-4">
          <div className="mb-3 flex items-center gap-2.5 px-2">
            <div className="flex h-8 w-8 items-center justify-center rounded-full bg-slate-900 text-xs font-bold text-white">
              {(user?.first_name?.[0] || 'A').toUpperCase()}
            </div>
            <div className="min-w-0">
              <p className="truncate text-xs font-bold text-slate-900">
                {user?.first_name || 'Admin'} {user?.last_name || ''}
              </p>
              <p className="truncate text-[10px] text-slate-400">{user?.email}</p>
            </div>
          </div>
          <button
            type="button"
            onClick={logout}
            className="flex w-full items-center gap-2 rounded-xl px-3.5 py-2 text-xs font-semibold text-rose-600 hover:bg-rose-50"
          >
            <LogOut className="h-4 w-4" />
            <span>Sign Out</span>
          </button>
        </div>
      </aside>

      {/* Main Content */}
      <div className="flex flex-1 flex-col">
        <header className="flex h-16 items-center justify-between border-b border-slate-200/80 bg-white px-6">
          <div className="relative w-72">
            <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
            <input
              type="text"
              placeholder="Search users, virtual accounts, or refs..."
              className="h-9 w-full rounded-xl border border-slate-200 bg-slate-50/70 pr-3 pl-9 text-xs focus:border-[#1D8BF1] focus:bg-white focus:outline-none"
            />
          </div>
          <div className="flex items-center gap-3 text-xs">
            <span className="rounded-full bg-emerald-50 px-2.5 py-1 text-[11px] font-semibold text-emerald-700">
              Ledger Healthy
            </span>
          </div>
        </header>

        <main className="mx-auto w-full max-w-7xl flex-1 p-6 sm:p-8">{children}</main>
      </div>
    </div>
  );
};