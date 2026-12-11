import React, { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { CheckCircle2, Eye, EyeOff } from 'lucide-react';
import { useAuth } from '../../context/AuthContext';
import { apiFetch } from '../../lib/api';

const AuthShell: React.FC<{ title: string; subtitle: string; children: React.ReactNode }> = ({
  title,
  subtitle,
  children,
}) => (
  <div className="flex min-h-screen flex-col justify-between bg-white px-4 py-6">
    <header className="mx-auto flex w-full max-w-6xl items-center justify-between">
      <Link to="/" className="flex items-center gap-2.5">
        <div className="flex h-8 w-8 items-center justify-center rounded-full bg-[#1D8BF1] text-white">
          <CheckCircle2 className="h-4.5 w-4.5 stroke-[2.5]" />
        </div>
        <span className="text-base font-bold text-slate-900">PaySplit</span>
      </Link>
      <div className="flex items-center gap-4 text-xs font-medium text-slate-600">
        <Link to="/login" className="hover:text-[#1D8BF1]">
          Sign in
        </Link>
        <Link
          to="/register"
          className="rounded-xl bg-[#1D8BF1] px-4 py-2 font-semibold text-white hover:bg-[#1674CC]"
        >
          Get Started
        </Link>
      </div>
    </header>

    <main className="mx-auto my-8 w-full max-w-md rounded-3xl border border-slate-200/80 bg-white p-7 shadow-xs">
      <h1 className="text-center text-xl font-bold text-slate-900">{title}</h1>
      <p className="mt-1.5 text-center text-xs text-slate-500">{subtitle}</p>
      <div className="mt-6">{children}</div>
    </main>

    <footer className="mx-auto flex w-full max-w-6xl items-center justify-between border-t border-slate-100 pt-4 text-[11px] text-slate-400">
      <span>PaySplit 2026 &nbsp;•&nbsp; Terms of Use &nbsp;•&nbsp; Privacy Policy</span>
      <span>English (Nigeria)</span>
    </footer>
  </div>
);

export const LoginPage: React.FC = () => {
  const { loginWithToken } = useAuth();
  const navigate = useNavigate();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [showPw, setShowPw] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setError(null);
    try {
      const res = await apiFetch<{ access_token: string; user: any }>('/api/v1/auth/login', {
        method: 'POST',
        body: JSON.stringify({ email, password }),
      });
      await loginWithToken(res.access_token, res.user);
      if (res.user.role === 'ADMIN') {
        navigate('/admin/overview');
      } else if (!res.user.email_verified) {
        navigate('/verify-email');
      } else {
        navigate('/dashboard');
      }
    } catch (err: any) {
      setError(err?.message || 'Invalid email or password');
    } finally {
      setLoading(false);
    }
  };

  return (
    <AuthShell title="Welcome back!" subtitle="Please enter your details to log into your account">
      {error && (
        <div className="mb-4 rounded-xl bg-rose-50 px-3.5 py-2.5 text-xs text-rose-700">{error}</div>
      )}
      <form onSubmit={handleSubmit} className="space-y-4">
        <div>
          <label className="block text-xs font-medium text-slate-700">Email</label>
          <input
            type="email"
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder="Enter your email"
            className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs focus:border-[#1D8BF1] focus:outline-none"
          />
        </div>
        <div>
          <label className="block text-xs font-medium text-slate-700">Password</label>
          <div className="relative mt-1.5">
            <input
              type={showPw ? 'text' : 'password'}
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="••••••••"
              className="w-full rounded-xl border border-slate-200 px-3.5 py-2.5 pr-10 text-xs focus:border-[#1D8BF1] focus:outline-none"
            />
            <button
              type="button"
              onClick={() => setShowPw(!showPw)}
              className="absolute top-1/2 right-3 -translate-y-1/2 text-slate-400"
            >
              {showPw ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
            </button>
          </div>
        </div>

        <button
          type="submit"
          disabled={loading}
          className="w-full rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC] disabled:opacity-50"
        >
          {loading ? 'Signing in...' : 'Sign in'}
        </button>

        <p className="text-center text-xs text-slate-500">
          Don&apos;t have an account?{' '}
          <Link to="/register" className="font-semibold text-[#1D8BF1] hover:underline">
            Create account
          </Link>
        </p>
      </form>
    </AuthShell>
  );
};

export const RegisterPage: React.FC = () => {
  const { loginWithToken } = useAuth();
  const navigate = useNavigate();
  const [firstName, setFirstName] = useState('');
  const [lastName, setLastName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    setError(null);
    try {
      const res = await apiFetch<{
        access_token: string;
        user: any;
        dev_verification_token?: string;
      }>('/api/v1/auth/register', {
        method: 'POST',
        body: JSON.stringify({
          first_name: firstName,
          last_name: lastName,
          email,
          password,
        }),
      });
      if (res.dev_verification_token) {
        sessionStorage.setItem('paysplit_dev_verify_token', res.dev_verification_token);
      }
      await loginWithToken(res.access_token, res.user);
      navigate('/verify-email');
    } catch (err: any) {
      setError(err?.message || 'Registration failed');
    } finally {
      setLoading(false);
    }
  };

  return (
    <AuthShell
      title="Create your PaySplit account"
      subtitle="Automate your salary distribution into savings wallets & family payouts"
    >
      {error && (
        <div className="mb-4 rounded-xl bg-rose-50 px-3.5 py-2.5 text-xs text-rose-700">{error}</div>
      )}
      <form onSubmit={handleSubmit} className="space-y-4">
        <div className="grid grid-cols-2 gap-3">
          <div>
            <label className="block text-xs font-medium text-slate-700">First Name</label>
            <input
              type="text"
              required
              value={firstName}
              onChange={(e) => setFirstName(e.target.value)}
              className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-slate-700">Last Name</label>
            <input
              type="text"
              required
              value={lastName}
              onChange={(e) => setLastName(e.target.value)}
              className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs"
            />
          </div>
        </div>
        <div>
          <label className="block text-xs font-medium text-slate-700">Email</label>
          <input
            type="email"
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs"
          />
        </div>
        <div>
          <label className="block text-xs font-medium text-slate-700">
            Password (min 8 chars, upper, lower &amp; number)
          </label>
          <input
            type="password"
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs"
          />
        </div>
        <button
          type="submit"
          disabled={loading}
          className="w-full rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white hover:bg-[#1674CC] disabled:opacity-50"
        >
          {loading ? 'Creating Account...' : 'Continue'}
        </button>
      </form>
    </AuthShell>
  );
};

export const OnboardingKycPage: React.FC = () => {
  const { refreshUser } = useAuth();
  const navigate = useNavigate();
  const [token, setToken] = useState(
    () => sessionStorage.getItem('paysplit_dev_verify_token') || ''
  );
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const verifyEmail = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await apiFetch('/api/v1/auth/verify-email', {
        method: 'POST',
        body: JSON.stringify({ token }),
      });
      await refreshUser();
      navigate('/kyc');
    } catch (err: any) {
      setError(err?.message || 'Invalid verification token');
    } finally {
      setBusy(false);
    }
  };

  return (
    <AuthShell
      title="Verify Your Email Address"
      subtitle="Enter your verification token to proceed to KYC onboarding"
    >
      {error && (
        <div className="mb-4 rounded-xl bg-rose-50 px-3.5 py-2.5 text-xs text-rose-700">{error}</div>
      )}

      <form onSubmit={verifyEmail} className="space-y-4">
        <div>
          <label className="block text-xs font-medium text-slate-700">Verification Token</label>
          <input
            type="text"
            required
            value={token}
            onChange={(e) => setToken(e.target.value)}
            placeholder="Paste verification token"
            className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 font-mono text-xs"
          />
        </div>
        <button
          type="submit"
          disabled={busy}
          className="w-full rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white hover:bg-[#1674CC] disabled:opacity-50"
        >
          {busy ? 'Verifying...' : 'Verify Email & Continue to KYC'}
        </button>
      </form>
    </AuthShell>
  );
};