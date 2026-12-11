import React, { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { Camera, CheckCircle2, Eye, EyeOff, ShieldCheck } from 'lucide-react';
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
  const { user, refreshUser } = useAuth();
  const navigate = useNavigate();
  const [token, setToken] = useState(
    () => sessionStorage.getItem('paysplit_dev_verify_token') || ''
  );
  const [phone, setPhone] = useState('+2348012345678');
  const [payday, setPayday] = useState(25);
  const [bvnLast4, setBvnLast4] = useState('4829');
  const [step, setStep] = useState<'VERIFY' | 'PROFILE' | 'KYC'>(
    user?.email_verified ? 'PROFILE' : 'VERIFY'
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
      setStep('PROFILE');
    } catch (err: any) {
      setError(err?.message || 'Invalid verification token');
    } finally {
      setBusy(false);
    }
  };

  const saveProfile = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await apiFetch('/api/v1/profile', {
        method: 'PUT',
        body: JSON.stringify({
          first_name: user?.first_name || 'Paul',
          last_name: user?.last_name || 'Clarke',
          country_code: 'NG',
          phone_e164: phone,
          expected_salary_day: Number(payday),
        }),
      });
      await refreshUser();
      setStep('KYC');
    } catch (err: any) {
      setError(err?.message || 'Failed to save profile');
    } finally {
      setBusy(false);
    }
  };

  const submitKyc = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await apiFetch('/api/v1/kyc/liveness', {
        method: 'POST',
        body: JSON.stringify({
          liveness_passed: true,
          capture_reference: `SELFIE-${Date.now()}`,
          bvn_last4: bvnLast4,
        }),
      });
      await refreshUser();
      navigate('/dashboard');
    } catch (err: any) {
      setError(err?.message || 'KYC verification failed');
    } finally {
      setBusy(false);
    }
  };

  return (
    <AuthShell
      title="Complete Account Verification"
      subtitle="Verify your email, confirm your salary schedule, and pass biometric liveness to unlock your Dedicated Virtual Salary Account"
    >
      {error && (
        <div className="mb-4 rounded-xl bg-rose-50 px-3.5 py-2.5 text-xs text-rose-700">{error}</div>
      )}

      {step === 'VERIFY' && (
        <form onSubmit={verifyEmail} className="space-y-4">
          <p className="text-xs font-semibold text-slate-800">Step 1 of 3: Verify Email Token</p>
          <input
            type="text"
            required
            value={token}
            onChange={(e) => setToken(e.target.value)}
            placeholder="Paste verification token"
            className="w-full rounded-xl border border-slate-200 px-3.5 py-2.5 font-mono text-xs"
          />
          <button
            type="submit"
            disabled={busy}
            className="w-full rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white"
          >
            {busy ? 'Verifying...' : 'Verify Email'}
          </button>
        </form>
      )}

      {step === 'PROFILE' && (
        <form onSubmit={saveProfile} className="space-y-4">
          <p className="text-xs font-semibold text-slate-800">
            Step 2 of 3: Profile &amp; Salary Day
          </p>
          <div>
            <label className="block text-xs font-medium text-slate-700">Phone (E.164)</label>
            <input
              type="text"
              required
              value={phone}
              onChange={(e) => setPhone(e.target.value)}
              className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-slate-700">
              Expected Salary Day (1–31)
            </label>
            <input
              type="number"
              min={1}
              max={31}
              required
              value={payday}
              onChange={(e) => setPayday(Number(e.target.value))}
              className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs"
            />
          </div>
          <button
            type="submit"
            disabled={busy}
            className="w-full rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white"
          >
            {busy ? 'Saving...' : 'Save & Continue to KYC'}
          </button>
        </form>
      )}

      {step === 'KYC' && (
        <form onSubmit={submitKyc} className="space-y-4">
          <div className="rounded-2xl border border-sky-100 bg-[#F2F8FF] p-4 text-center">
            <Camera className="mx-auto h-8 w-8 text-[#1D8BF1]" />
            <p className="mt-2 text-xs font-bold text-slate-900">Biometric Selfie Liveness Check</p>
            <p className="mt-0.5 text-[11px] text-slate-500">
              Face centered &amp; illuminated • Liveness ready
            </p>
          </div>
          <div>
            <label className="block text-xs font-medium text-slate-700">BVN Last 4 Digits</label>
            <input
              type="text"
              maxLength={4}
              pattern="\d{4}"
              required
              value={bvnLast4}
              onChange={(e) => setBvnLast4(e.target.value.replace(/\D/g, ''))}
              className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 font-mono text-xs"
            />
          </div>
          <button
            type="submit"
            disabled={busy}
            className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white"
          >
            <ShieldCheck className="h-4 w-4" />
            <span>{busy ? 'Provisioning Virtual Account...' : 'Pass Liveness & Unlock Account'}</span>
          </button>
        </form>
      )}
    </AuthShell>
  );
};