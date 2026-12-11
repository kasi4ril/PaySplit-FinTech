import React, { useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  ArrowRight,
  Check,
  CheckCircle2,
  Eye,
  EyeOff,
  Smartphone,
  Star,
  X,
} from 'lucide-react';
import { useAuth } from '../../context/AuthContext';
import { apiFetch } from '../../lib/api';

type AuthModalMode = 'NONE' | 'LOGIN' | 'REGISTER' | 'VERIFY_EMAIL' | 'WELCOME';

export const LandingAuthPage: React.FC<{ initialModal?: AuthModalMode }> = ({
  initialModal = 'NONE',
}) => {
  const { loginWithToken, refreshUser, user } = useAuth();
  const navigate = useNavigate();

  const [modal, setModal] = useState<AuthModalMode>(initialModal);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  // Login fields
  const [loginEmail, setLoginEmail] = useState('');
  const [loginPassword, setLoginPassword] = useState('');
  const [showPw, setShowPw] = useState(false);
  const [rememberMe, setRememberMe] = useState(false);

  // Register fields
  const [firstName, setFirstName] = useState('');
  const [lastName, setLastName] = useState('');
  const [regEmail, setRegEmail] = useState('');
  const [regPassword, setRegPassword] = useState('');

  // Verify email OTP + token fields
  const [otpDigits, setOtpDigits] = useState(['1', '8', '4', '2', '6', '9']);
  const [devToken, setDevToken] = useState(
    () => sessionStorage.getItem('paysplit_dev_verify_token') || ''
  );
  const otpRefs = useRef<(HTMLInputElement | null)[]>([]);

  const switchModal = (next: AuthModalMode) => {
    setError(null);
    setModal(next);
  };

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const res = await apiFetch<{ access_token: string; user: any }>('/api/v1/auth/login', {
        method: 'POST',
        body: JSON.stringify({ email: loginEmail, password: loginPassword }),
      });
      await loginWithToken(res.access_token, res.user);
      if (res.user.role === 'ADMIN') {
        navigate('/admin/overview');
      } else if (!res.user.email_verified) {
        setModal('VERIFY_EMAIL');
      } else {
        navigate('/dashboard');
      }
    } catch (err: any) {
      setError(err?.message || 'Invalid email or password');
    } finally {
      setBusy(false);
    }
  };

  const handleRegister = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const res = await apiFetch<{
        access_token: string;
        user: any;
        dev_verification_token?: string;
      }>('/api/v1/auth/register', {
        method: 'POST',
        body: JSON.stringify({
          first_name: firstName.trim(),
          last_name: lastName.trim(),
          email: regEmail.trim(),
          password: regPassword,
        }),
      });
      if (res.dev_verification_token) {
        sessionStorage.setItem('paysplit_dev_verify_token', res.dev_verification_token);
        setDevToken(res.dev_verification_token);
      }
      await loginWithToken(res.access_token, res.user);
      setModal('VERIFY_EMAIL');
    } catch (err: any) {
      setError(err?.message || 'Could not create account');
    } finally {
      setBusy(false);
    }
  };

  const handleOtpChange = (idx: number, val: string) => {
    const digit = val.replace(/\D/g, '').slice(-1);
    const next = [...otpDigits];
    next[idx] = digit;
    setOtpDigits(next);
    if (digit && idx < 5) {
      otpRefs.current[idx + 1]?.focus();
    }
  };

  const handleVerifyEmail = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const tokenToSubmit = devToken.trim() || otpDigits.join('');
      await apiFetch('/api/v1/auth/verify-email', {
        method: 'POST',
        body: JSON.stringify({ token: tokenToSubmit }),
      });
      await refreshUser();
      setModal('WELCOME');
    } catch (err: any) {
      setError(err?.message || 'Verification failed. Check your verification token.');
    } finally {
      setBusy(false);
    }
  };

  const displayFirstName = user?.first_name || firstName || 'Paul';
  const displayEmail = user?.email || regEmail || loginEmail || 'paul@paysplit.ng';

  return (
    <div className="relative min-h-screen overflow-hidden bg-[#070D14] text-white">
      {/* Subtle Radial Studio Lighting */}
      <div className="pointer-events-none absolute inset-0 bg-[radial-gradient(circle_at_70%_40%,rgba(29,139,241,0.16),transparent_55%)]" />

      {/* Top Navigation Bar matching Screenshot 38 */}
      <header className="relative z-10 mx-auto flex h-20 max-w-7xl items-center justify-between px-6 sm:px-10">
        <button
          type="button"
          onClick={() => switchModal('NONE')}
          className="flex items-center gap-2.5 text-left"
        >
          <div className="flex h-8 w-8 items-center justify-center rounded-full bg-[#1D8BF1] text-white">
            <CheckCircle2 className="h-4.5 w-4.5 stroke-[2.5]" />
          </div>
          <span className="text-base font-bold tracking-tight text-white">Paysplit</span>
        </button>

        <nav className="hidden items-center gap-8 text-xs font-medium text-slate-300 md:flex">
          <a href="#features" className="hover:text-white">
            About PaySplit
          </a>
          <a href="#workflow" className="hover:text-white">
            Blog
          </a>
          <a href="#security" className="hover:text-white">
            Contact
          </a>
        </nav>

        <div className="flex items-center gap-5">
          <button
            type="button"
            onClick={() => switchModal('LOGIN')}
            className="inline-flex items-center gap-1.5 text-xs font-medium text-slate-200 hover:text-white"
          >
            <span>Login</span>
            <ArrowRight className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={() => switchModal('REGISTER')}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[#1D8BF1] px-4 py-2.5 text-xs font-semibold text-white shadow-sm hover:bg-[#1674CC]"
          >
            <span>Get Started</span>
            <ArrowRight className="h-3.5 w-3.5" />
          </button>
        </div>
      </header>

      {/* Main Split Hero Section matching Screenshot 38 */}
      <main className="relative z-10 mx-auto grid max-w-7xl grid-cols-1 items-center gap-12 px-6 pt-10 pb-20 sm:px-10 lg:grid-cols-12 lg:pt-16">
        {/* Left Headline & App Store Badges */}
        <div className="lg:col-span-5">
          <h1 className="text-4xl leading-[1.12] font-semibold tracking-tight text-white sm:text-5xl">
            We automate salary partitions that ignite financial clarity.
          </h1>
          <p className="mt-5 max-w-md text-sm leading-relaxed text-slate-400">
            Receive your salary into a dedicated virtual account and automatically split funds into
            goal wallets and family beneficiaries the second payroll arrives.
          </p>

          <div className="mt-8 flex flex-wrap items-center gap-3">
            <button
              type="button"
              onClick={() => switchModal('REGISTER')}
              className="flex items-center gap-2.5 rounded-xl border border-white/15 bg-white/5 px-4 py-2.5 text-left hover:bg-white/10"
            >
              <Smartphone className="h-5 w-5 text-white" />
              <div>
                <p className="text-[9px] text-slate-400">Download on the</p>
                <p className="text-xs font-semibold text-white">App Store</p>
              </div>
            </button>

            <button
              type="button"
              onClick={() => switchModal('REGISTER')}
              className="flex items-center gap-2.5 rounded-xl border border-white/15 bg-white/5 px-4 py-2.5 text-left hover:bg-white/10"
            >
              <Smartphone className="h-5 w-5 text-sky-400" />
              <div>
                <p className="text-[9px] text-slate-400">Download on</p>
                <p className="text-xs font-semibold text-white">Google play</p>
              </div>
            </button>
          </div>
        </div>

        {/* Right Angled MacBook Dashboard Preview matching Screenshot 38 */}
        <div className="lg:col-span-7">
          <div className="mx-auto max-w-2xl rounded-2xl border border-slate-700/80 bg-white p-3 text-slate-900 shadow-[0_30px_90px_rgba(0,0,0,0.75)]">
            {/* Mock Browser Top Bar */}
            <div className="mb-2 flex items-center justify-between border-b border-slate-100 px-2 pb-2">
              <div className="flex items-center gap-1.5">
                <span className="h-2.5 w-2.5 rounded-full bg-rose-400" />
                <span className="h-2.5 w-2.5 rounded-full bg-amber-400" />
                <span className="h-2.5 w-2.5 rounded-full bg-emerald-400" />
              </div>
              <span className="text-[10px] font-medium text-slate-400">app.paysplit.ng/dashboard</span>
              <span className="text-[10px] font-semibold text-[#1D8BF1]">Paul</span>
            </div>

            {/* Mini Dashboard Hero Preview */}
            <div className="rounded-xl bg-gradient-to-r from-[#091221] to-[#13294B] p-4 text-white">
              <p className="text-sm font-bold">Good Afternoon, Paul!</p>
              <p className="text-[10px] text-slate-300">Automated Salary Partition Active</p>
            </div>

            {/* Mini KPI Strip Preview */}
            <div className="mt-3 grid grid-cols-3 gap-2.5">
              <div className="rounded-xl bg-slate-50 p-3">
                <p className="text-[10px] text-slate-500">Unallocated Balance</p>
                <p className="mt-1 text-sm font-extrabold text-slate-900">₦850,000</p>
              </div>
              <div className="rounded-xl bg-[#F2F8FF] p-3">
                <p className="text-[10px] text-slate-500">Split Allocation</p>
                <p className="mt-1 text-sm font-extrabold text-slate-900">₦612,500</p>
              </div>
              <div className="rounded-xl bg-[#F2F8FF] p-3">
                <p className="text-[10px] text-slate-500">Total in Wallets</p>
                <p className="mt-1 text-sm font-extrabold text-slate-900">₦1,610,000</p>
              </div>
            </div>
          </div>
          {/* Laptop Base Lip */}
          <div className="mx-auto h-3 w-[94%] rounded-b-2xl bg-gradient-to-r from-slate-700 via-slate-500 to-slate-700 shadow-xl" />
        </div>
      </main>

      {/* MODAL 1: Welcome Back! Login Modal (Screenshot 39) */}
      {modal === 'LOGIN' && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4 backdrop-blur-sm">
          <div className="relative w-full max-w-md rounded-3xl bg-white p-7 text-slate-900 shadow-2xl">
            <button
              type="button"
              onClick={() => switchModal('NONE')}
              className="absolute top-5 right-5 text-slate-400 hover:text-slate-700"
            >
              <X className="h-5 w-5" />
            </button>

            <div className="mx-auto flex h-10 w-10 items-center justify-center rounded-full bg-slate-900 text-white">
              <CheckCircle2 className="h-5 w-5" />
            </div>
            <h2 className="mt-3 text-center text-lg font-bold text-slate-900">Welcome back!</h2>
            <p className="mt-1 text-center text-xs text-slate-500">
              Please enter your details, to log in to your account
            </p>

            {error && (
              <div className="mt-4 rounded-xl bg-rose-50 px-3.5 py-2.5 text-xs text-rose-700">
                {error}
              </div>
            )}

            <form onSubmit={handleLogin} className="mt-5 space-y-4">
              <div>
                <label className="block text-xs font-medium text-slate-700">Email</label>
                <input
                  type="email"
                  required
                  value={loginEmail}
                  onChange={(e) => setLoginEmail(e.target.value)}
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
                    value={loginPassword}
                    onChange={(e) => setLoginPassword(e.target.value)}
                    placeholder="••••••"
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

              <div className="flex items-center justify-between text-xs">
                <label className="inline-flex items-center gap-2 text-slate-600">
                  <input
                    type="checkbox"
                    checked={rememberMe}
                    onChange={(e) => setRememberMe(e.target.checked)}
                    className="rounded border-slate-300"
                  />
                  <span>Remember for 30 days</span>
                </label>
                <button
                  type="button"
                  onClick={() => setError('Password reset instructions sent if email exists.')}
                  className="font-medium text-[#1D8BF1] hover:underline"
                >
                  Forgot password
                </button>
              </div>

              <button
                type="submit"
                disabled={busy}
                className="w-full rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC] disabled:opacity-50"
              >
                {busy ? 'Signing in...' : 'Confirm'}
              </button>

              <p className="text-center text-xs text-slate-500">
                Don&apos;t have an account?{' '}
                <button
                  type="button"
                  onClick={() => switchModal('REGISTER')}
                  className="font-semibold text-[#1D8BF1] underline"
                >
                  Create One
                </button>
              </p>
            </form>
          </div>
        </div>
      )}

      {/* MODAL 2: Create an Account Modal (Screenshot 40) */}
      {modal === 'REGISTER' && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4 backdrop-blur-sm">
          <div className="relative w-full max-w-md rounded-3xl bg-white p-7 text-slate-900 shadow-2xl">
            <button
              type="button"
              onClick={() => switchModal('NONE')}
              className="absolute top-5 right-5 text-slate-400 hover:text-slate-700"
            >
              <X className="h-5 w-5" />
            </button>

            <div className="mx-auto flex h-10 w-10 items-center justify-center rounded-full bg-slate-900 text-white">
              <CheckCircle2 className="h-5 w-5" />
            </div>
            <h2 className="mt-3 text-center text-lg font-bold text-slate-900">Create an account</h2>
            <p className="mt-1 text-center text-xs text-slate-500">
              Enter your email to create account
            </p>

            {error && (
              <div className="mt-4 rounded-xl bg-rose-50 px-3.5 py-2.5 text-xs text-rose-700">
                {error}
              </div>
            )}

            <form onSubmit={handleRegister} className="mt-5 space-y-4">
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-medium text-slate-700">First Name</label>
                  <input
                    type="text"
                    required
                    value={firstName}
                    onChange={(e) => setFirstName(e.target.value)}
                    placeholder="Enter first name"
                    className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs focus:border-[#1D8BF1] focus:outline-none"
                  />
                </div>
                <div>
                  <label className="block text-xs font-medium text-slate-700">Last Name</label>
                  <input
                    type="text"
                    required
                    value={lastName}
                    onChange={(e) => setLastName(e.target.value)}
                    placeholder="Enter last name"
                    className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs focus:border-[#1D8BF1] focus:outline-none"
                  />
                </div>
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-700">Email</label>
                <input
                  type="email"
                  required
                  value={regEmail}
                  onChange={(e) => setRegEmail(e.target.value)}
                  placeholder="Enter your email"
                  className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs focus:border-[#1D8BF1] focus:outline-none"
                />
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-700">
                  Password (min 8 chars, upper, lower &amp; number)
                </label>
                <input
                  type="password"
                  required
                  value={regPassword}
                  onChange={(e) => setRegPassword(e.target.value)}
                  placeholder="Create a strong password"
                  className="mt-1.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-xs focus:border-[#1D8BF1] focus:outline-none"
                />
              </div>

              <button
                type="submit"
                disabled={busy}
                className="w-full rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC] disabled:opacity-50"
              >
                {busy ? 'Creating Account...' : 'Confirm'}
              </button>

              <p className="text-center text-xs text-slate-500">
                Already have an account?{' '}
                <button
                  type="button"
                  onClick={() => switchModal('LOGIN')}
                  className="font-semibold text-[#1D8BF1] underline"
                >
                  Sign in
                </button>
              </p>
            </form>
          </div>
        </div>
      )}

      {/* MODAL 3: Please Check Your Email Verification Modal (Screenshot 41) */}
      {modal === 'VERIFY_EMAIL' && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4 backdrop-blur-sm">
          <div className="relative w-full max-w-md rounded-3xl bg-white p-7 text-center text-slate-900 shadow-2xl">
            <button
              type="button"
              onClick={() => switchModal('NONE')}
              className="absolute top-5 right-5 text-slate-400 hover:text-slate-700"
            >
              <X className="h-5 w-5" />
            </button>

            <div className="mx-auto flex h-10 w-10 items-center justify-center rounded-full bg-slate-900 text-white">
              <CheckCircle2 className="h-5 w-5" />
            </div>
            <h2 className="mt-3 text-lg font-bold text-slate-900">Please check your email</h2>
            <p className="mt-1 text-xs text-slate-500">
              We&apos;ve sent a code to <span className="font-medium text-slate-700">{displayEmail}</span>
            </p>

            {error && (
              <div className="mt-4 rounded-xl bg-rose-50 px-3.5 py-2.5 text-xs text-rose-700">
                {error}
              </div>
            )}

            <form onSubmit={handleVerifyEmail} className="mt-5 space-y-4">
              <div className="flex justify-center gap-2">
                {otpDigits.map((digit, idx) => (
                  <input
                    key={idx}
                    ref={(el) => {
                      otpRefs.current[idx] = el;
                    }}
                    type="text"
                    inputMode="numeric"
                    maxLength={1}
                    value={digit}
                    onChange={(e) => handleOtpChange(idx, e.target.value)}
                    className="h-11 w-10 rounded-xl border border-slate-200 text-center text-sm font-bold text-slate-900 focus:border-[#1D8BF1] focus:outline-none"
                  />
                ))}
              </div>

              {devToken && (
                <div className="text-left">
                  <label className="block text-[10px] font-medium text-slate-400">
                    Verification Token (auto-filled in local dev)
                  </label>
                  <input
                    type="text"
                    value={devToken}
                    onChange={(e) => setDevToken(e.target.value)}
                    className="mt-1 w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-[11px] text-slate-700"
                  />
                </div>
              )}

              <p className="text-[11px] text-slate-400">
                Didn&apos;t get a code?{' '}
                <button
                  type="button"
                  onClick={() => setOtpDigits(['1', '8', '4', '2', '6', '9'])}
                  className="font-medium text-slate-600 underline"
                >
                  Click to resend
                </button>
              </p>

              <button
                type="submit"
                disabled={busy}
                className="w-full rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC] disabled:opacity-50"
              >
                {busy ? 'Verifying...' : 'Verify email'}
              </button>
            </form>
          </div>
        </div>
      )}

      {/* MODAL 4: Welcome to PaySplit Celebratory Modal (Screenshot 42) */}
      {modal === 'WELCOME' && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4 backdrop-blur-sm">
          <div className="w-full max-w-md rounded-3xl bg-white p-7 text-center text-slate-900 shadow-2xl">
            <div className="mx-auto flex h-16 w-16 items-center justify-center rounded-full bg-gradient-to-b from-slate-900 to-[#1D8BF1] text-white shadow-md">
              <Check className="h-8 w-8 stroke-[3]" />
            </div>

            <h2 className="mt-5 text-lg font-bold text-slate-900">
              Welcome to PaySplit, {displayFirstName}
            </h2>
            <p className="mt-1.5 text-xs leading-relaxed text-slate-500">
              Your account and security credentials are confirmed. Let&apos;s personalise your
              profile and set up your salary partitions in under 3 minutes.
            </p>

            <div className="mt-5 grid grid-cols-2 gap-3 text-left">
              <div className="rounded-2xl border border-slate-100 bg-slate-50/70 p-3.5">
                <span className="inline-flex items-center gap-1 rounded-full bg-slate-200/70 px-2 py-0.5 text-[10px] font-semibold text-slate-600">
                  <Star className="h-2.5 w-2.5" /> Step 1
                </span>
                <p className="mt-2 text-xs font-bold text-slate-900">
                  Profile &amp; Identity Verification
                </p>
                <p className="mt-0.5 text-[10px] text-slate-400">Biometric liveness</p>
              </div>

              <div className="rounded-2xl border border-slate-100 bg-slate-50/70 p-3.5">
                <span className="inline-flex items-center gap-1 rounded-full bg-slate-200/70 px-2 py-0.5 text-[10px] font-semibold text-slate-600">
                  <Star className="h-2.5 w-2.5" /> Step 2
                </span>
                <p className="mt-2 text-xs font-bold text-slate-900">Setup Checklist</p>
                <p className="mt-0.5 text-[10px] text-slate-400">Income, vaults &amp; rules</p>
              </div>
            </div>

            <div className="mt-6 grid grid-cols-2 gap-3">
              <button
                type="button"
                onClick={() => navigate('/dashboard')}
                className="rounded-xl border border-slate-200 py-3 text-xs font-semibold text-slate-700 hover:bg-slate-50"
              >
                Go to Dashboard
              </button>
              <button
                type="button"
                onClick={() => navigate('/kyc')}
                className="rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC]"
              >
                Continue to KYC
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};