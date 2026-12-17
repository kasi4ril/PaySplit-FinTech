import React, { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  ArrowRight,
  Bell,
  Check,
  CheckCircle2,
  ChevronRight,
  Eye,
  EyeOff,
  Plus,
  Search,
  Star,
  Upload,
  X,
} from 'lucide-react';
import { useAuth } from '../../context/AuthContext';
import { apiFetch } from '../../lib/api';

type AuthModalMode = 'NONE' | 'LOGIN' | 'REGISTER' | 'VERIFY_EMAIL' | 'WELCOME';

const PaySplitLogoMark: React.FC<{ className?: string }> = ({ className = 'h-7 w-7' }) => (
  <svg viewBox="0 0 32 32" fill="none" className={className} aria-hidden="true">
    <circle cx="16" cy="16" r="14" fill="#279AF1" />
    <path
      d="M8.2 23.8L23.8 8.2"
      stroke="#06080B"
      strokeWidth="3.4"
      strokeLinecap="round"
    />
  </svg>
);

const AppleLogoIcon: React.FC = () => (
  <svg viewBox="0 0 24 24" fill="currentColor" className="h-5 w-5 text-white" aria-hidden="true">
    <path d="M18.71 19.5c-.83 1.24-1.71 2.45-3.05 2.47-1.34.03-1.77-.79-3.29-.79-1.53 0-2 .77-3.27.82-1.31.05-2.3-1.32-3.14-2.53C4.25 17 2.94 12.45 4.7 9.39c.87-1.52 2.43-2.48 4.12-2.51 1.28-.02 2.5.87 3.29.87.78 0 2.26-1.07 3.81-.91.65.03 2.47.26 3.64 1.98-.09.06-2.17 1.28-2.15 3.81.03 3.02 2.65 4.03 2.68 4.04-.03.07-.42 1.44-1.38 2.83M15.96 6.32c.67-.81 1.12-1.94 1-3.07-.96.04-2.13.64-2.82 1.45-.61.7-.115 1.85-1.01 2.96 1.07.08 2.16-.53 2.83-1.34" />
  </svg>
);

const GooglePlayIcon: React.FC = () => (
  <svg viewBox="0 0 24 24" className="h-5 w-5" aria-hidden="true">
    <path
      fill="#38BDF8"
      d="M3.6 2.4c-.3.3-.5.8-.5 1.4v16.4c0 .6.2 1.1.5 1.4l.1.1 9.2-9.2v-.2L3.7 2.3l-.1.1z"
    />
    <path
      fill="#FACC15"
      d="M16 15.5l-3.1-3.1v-.2L16 9.1l.1.1 3.6 2.1c1 .6 1 1.5 0 2.1l-3.6 2-.1.1z"
    />
    <path
      fill="#F43F5E"
      d="M16.1 15.4L12.9 12.2 3.6 21.5c.3.4.9.4 1.6 0l10.9-6.1z"
    />
    <path
      fill="#34D399"
      d="M16.1 9.1L5.2 2.9c-.7-.4-1.3-.4-1.6 0l9.3 9.3 3.2-3.1z"
    />
  </svg>
);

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
  const [confirmPassword, setConfirmPassword] = useState('');

  // Verify email OTP fields. Empty by default — the code arrives by email.
  const [otpDigits, setOtpDigits] = useState(['', '', '', '', '', '']);
  const [devToken, setDevToken] = useState(
    () => sessionStorage.getItem('paysplit_dev_verify_token') || ''
  );
  const [devOtp, setDevOtp] = useState(
    () => sessionStorage.getItem('paysplit_dev_otp') || ''
  );
  const [verifyEmailAddress, setVerifyEmailAddress] = useState('');
  const [resendIn, setResendIn] = useState(0);
  const [emailSent, setEmailSent] = useState(true);
  const [resending, setResending] = useState(false);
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
        setVerifyEmailAddress(res.user.email);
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
    setError(null);
    if (regPassword.length < 8) {
      setError('Password must be at least 8 characters.');
      return;
    }
    if (regPassword !== confirmPassword) {
      setError('Passwords do not match.');
      return;
    }
    setBusy(true);
    try {
      const res = await apiFetch<{
        access_token: string;
        user: any;
        dev_verification_token?: string;
        dev_otp?: string;
        email_sent?: boolean;
        dev_email_error?: string;
      }>('/api/v1/auth/register', {
        method: 'POST',
        body: JSON.stringify({
          first_name: firstName.trim(),
          last_name: lastName.trim(),
          email: regEmail.trim(),
          password: regPassword,
          confirm_password: confirmPassword,
        }),
      });
      if (res.dev_verification_token) {
        sessionStorage.setItem('paysplit_dev_verify_token', res.dev_verification_token);
        setDevToken(res.dev_verification_token);
      }
      if (res.dev_otp) {
        sessionStorage.setItem('paysplit_dev_otp', res.dev_otp);
        setDevOtp(res.dev_otp);
      }
      if (res.access_token && res.user) {
        await loginWithToken(res.access_token, res.user);
      }
      setVerifyEmailAddress(res.user?.email || regEmail.trim());
      setEmailSent(res.email_sent !== false);
      setResendIn(60);
      setModal('VERIFY_EMAIL');
    } catch (err: any) {
      setError(err?.message || 'Could not create account');
    } finally {
      setBusy(false);
    }
  };

  // Countdown that gates the "resend code" action.
  useEffect(() => {
    if (resendIn <= 0) return;
    const timer = window.setInterval(() => setResendIn((s) => (s > 0 ? s - 1 : 0)), 1000);
    return () => window.clearInterval(timer);
  }, [resendIn]);

  // Deep link: /verify-email?token=… verifies without requiring manual input.
  useEffect(() => {
    const urlToken = new URLSearchParams(window.location.search).get('token');
    if (!urlToken || initialModal !== 'VERIFY_EMAIL') return;
    let cancelled = false;
    (async () => {
      try {
        await apiFetch('/api/v1/auth/verify-email', {
          method: 'POST',
          body: JSON.stringify({ token: urlToken }),
        });
        if (!cancelled) {
          await refreshUser();
          setModal('WELCOME');
        }
      } catch (err: any) {
        if (!cancelled) setError(err?.message || 'This verification link is invalid or has expired.');
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [initialModal]);

  const handleOtpChange = (idx: number, val: string) => {
    const digit = val.replace(/\D/g, '').slice(-1);
    const next = [...otpDigits];
    next[idx] = digit;
    setOtpDigits(next);
    if (digit && idx < 5) {
      otpRefs.current[idx + 1]?.focus();
    }
  };

  const handleOtpKeyDown = (idx: number, e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Backspace' && !otpDigits[idx] && idx > 0) {
      otpRefs.current[idx - 1]?.focus();
    }
  };

  const handleOtpPaste = (e: React.ClipboardEvent<HTMLInputElement>) => {
    const pasted = e.clipboardData.getData('text').replace(/\D/g, '').slice(0, 6);
    if (pasted.length === 0) return;
    e.preventDefault();
    const next = ['', '', '', '', '', ''];
    pasted.split('').forEach((d, i) => {
      next[i] = d;
    });
    setOtpDigits(next);
    otpRefs.current[Math.min(pasted.length, 5)]?.focus();
  };

  const handleVerifyEmail = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const code = otpDigits.join('');
      const hasPartialCode = code.length > 0 && code.length < 6;
      if (hasPartialCode) {
        setError('Enter all 6 digits from your email.');
        return;
      }
      // A full six-digit code is the primary path; the dev token remains as a
      // convenience when the server returns it in non-production.
      const body =
        code.length === 6
          ? { email: verifyEmailAddress || displayEmail, code }
          : { token: devToken.trim() };
      if (code.length !== 6 && !devToken.trim()) {
        setError('Enter the 6-digit code from your email.');
        return;
      }
      await apiFetch('/api/v1/auth/verify-email', {
        method: 'POST',
        body: JSON.stringify(body),
      });
      sessionStorage.removeItem('paysplit_dev_otp');
      sessionStorage.removeItem('paysplit_dev_verify_token');
      await refreshUser();
      setModal('WELCOME');
    } catch (err: any) {
      setError(err?.message || 'Verification failed. Check the code and try again.');
    } finally {
      setBusy(false);
    }
  };

  const handleResend = async () => {
    if (resendIn > 0 || resending) return;
    setResending(true);
    setError(null);
    try {
      const res = await apiFetch<{ dev_otp?: string }>('/api/v1/auth/resend-verification', {
        method: 'POST',
        body: JSON.stringify({ email: verifyEmailAddress || displayEmail }),
      });
      if (res?.dev_otp) {
        sessionStorage.setItem('paysplit_dev_otp', res.dev_otp);
        setDevOtp(res.dev_otp);
      }
      setOtpDigits(['', '', '', '', '', '']);
      setResendIn(60);
    } catch (err: any) {
      setError(err?.message || 'Could not resend the code yet.');
    } finally {
      setResending(false);
    }
  };

  const displayFirstName = user?.first_name || firstName || 'Paul';
  const displayEmail = user?.email || regEmail || loginEmail || 'paul@paysplit.ng';

  return (
    <div className="relative flex min-h-screen flex-col justify-between overflow-hidden bg-[#050608] text-white selection:bg-[#279AF1] selection:text-white">
      {/* Studio Backdrop & Cool Slate Spotlight */}
      <div
        className="pointer-events-none absolute inset-0"
        style={{
          background:
            'radial-gradient(58% 55% at 62% 46%, rgba(36, 49, 60, 0.52) 0%, rgba(11, 14, 18, 0.94) 58%, #040507 100%)',
        }}
      />

      {/* Top Navigation Bar */}
      <header className="relative z-30 mx-auto flex h-24 w-full max-w-[1380px] items-center justify-between px-6 sm:px-14">
        <button
          type="button"
          onClick={() => switchModal('NONE')}
          className="flex items-center gap-2.5 text-left"
        >
          <PaySplitLogoMark className="h-7 w-7" />
          <span className="text-[17px] font-semibold tracking-tight text-white">Paysplit</span>
        </button>

        <nav className="hidden items-center gap-10 text-[13px] font-normal text-slate-200 md:flex">
          <a
            href="#about"
            onClick={(e) => e.preventDefault()}
            className="transition hover:text-white"
          >
            About PaySplit
          </a>
          <a
            href="#blog"
            onClick={(e) => e.preventDefault()}
            className="transition hover:text-white"
          >
            Blog
          </a>
          <a
            href="#contact"
            onClick={(e) => e.preventDefault()}
            className="transition hover:text-white"
          >
            Contact
          </a>
        </nav>

        <div className="flex items-center gap-7">
          <button
            type="button"
            onClick={() => switchModal('LOGIN')}
            className="inline-flex items-center gap-1.5 text-[13px] font-normal text-slate-200 transition hover:text-white"
          >
            <span>Login</span>
            <ArrowRight className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={() => switchModal('REGISTER')}
            className="inline-flex items-center gap-2 rounded-xl bg-[#279AF1] px-5 py-3 text-[13px] font-medium text-white shadow-[0_8px_24px_rgba(39,154,241,0.28)] transition hover:bg-[#1B86D9]"
          >
            <span>Get Started</span>
            <ArrowRight className="h-3.5 w-3.5" />
          </button>
        </div>
      </header>

      {/* Main Split Hero Section (1440 x 801 Figma Composition) */}
      <main className="relative z-20 mx-auto grid w-full max-w-[1380px] flex-1 grid-cols-1 items-start gap-2 px-5 pt-2 pb-10 sm:px-12 lg:grid-cols-12 lg:pt-4 lg:pb-10">
        {/* Left Column: Clean 4-Line Display Headline & Store Badges */}
        <div className="z-30 lg:col-span-5 lg:pt-[96px]">
          <h1 className="text-[40px] leading-[1.04] font-normal tracking-[-0.035em] text-white sm:text-[50px] lg:text-[58px] xl:text-[60px]">
            We automate
            <br />
            salary partitions
            <br />
            that ignite
            <br />
            financial clarity.
          </h1>

          <div className="mt-8 flex flex-wrap items-center gap-4">
            <button
              type="button"
              onClick={() => switchModal('REGISTER')}
              className="flex items-center gap-3.5 rounded-2xl border border-white/15 bg-[#15181C]/95 px-5 py-3 text-left transition hover:border-white/30 hover:bg-[#1D2228]"
            >
              <AppleLogoIcon />
              <div className="leading-tight">
                <p className="text-[10px] font-normal text-slate-300">Download on the</p>
                <p className="text-[16px] font-semibold tracking-tight text-white">App Store</p>
              </div>
            </button>

            <button
              type="button"
              onClick={() => switchModal('REGISTER')}
              className="flex items-center gap-3.5 rounded-2xl border border-white/15 bg-[#15181C]/95 px-5 py-3 text-left transition hover:border-white/30 hover:bg-[#1D2228]"
            >
              <GooglePlayIcon />
              <div className="leading-tight">
                <p className="text-[10px] font-normal text-slate-300">Download on</p>
                <p className="text-[16px] font-semibold tracking-tight text-white">Google play</p>
              </div>
            </button>
          </div>
        </div>

        {/* Right Column: Pulled Close to Left Headline, Top Aligned with "salary partitions", Resting Flush on Table Edge */}
        <div className="relative z-20 flex items-start justify-start lg:col-span-7 lg:mt-[78px] lg:-ml-24">
          <div
            className="relative w-full max-w-[780px] origin-top-left select-none scale-[1.16] lg:translate-x-[44px]"
            style={{
              perspective: '1550px',
            }}
          >
            {/* Tilted MacBook Pro Display Lid with Protruding Right Aluminum Edge */}
            <div
              className="relative mx-auto w-[86%] origin-bottom-left rounded-t-[18px] border-t-[5px] border-r-[12px] border-b-[4px] border-l-[5px] border-t-[#1A1D22] border-r-[#2F353F] border-b-[#14171B] border-l-[#1A1D22] bg-[#0B0E12] shadow-[-22px_34px_90px_rgba(0,0,0,0.95)] ring-1 ring-white/20"
              style={{
                transform: 'rotateY(-15deg) rotateX(7deg) rotateZ(-3.2deg)',
              }}
            >
              {/* MacBook Camera Notch */}
              <div className="absolute top-0 left-1/2 z-30 h-2.5 w-16 -translate-x-1/2 rounded-b-md bg-[#0E1013]" />

              {/* Inner Screen Viewport */}
              <div className="overflow-hidden rounded-t-[12px] bg-[#F4F6F9] text-slate-900">
                {/* App Top Bar inside Screen */}
                <div className="flex items-center justify-between border-b border-slate-200/80 bg-white px-3.5 py-1.5">
                  <div className="flex items-center gap-1.5">
                    <PaySplitLogoMark className="h-3.5 w-3.5" />
                    <span className="text-[9px] font-bold text-slate-900">Paysplit</span>
                  </div>

                  <div className="hidden items-center gap-3.5 text-[7.5px] font-medium text-slate-500 sm:flex">
                    <span className="border-b-2 border-[#279AF1] pb-0.5 font-semibold text-slate-900">
                      Dashboard
                    </span>
                    <span>Transactions</span>
                    <span>My Wallets</span>
                    <span>Split Rules</span>
                  </div>

                  <div className="flex items-center gap-1.5 text-slate-500">
                    <Search className="h-2.5 w-2.5" />
                    <Bell className="h-2.5 w-2.5" />
                    <div className="flex items-center gap-1 rounded-full bg-slate-100 px-1.5 py-0.5">
                      <span className="h-2.5 w-2.5 rounded-full bg-amber-500" />
                      <span className="text-[7px] font-semibold text-slate-700">Paul</span>
                    </div>
                  </div>
                </div>

                {/* Dark Greeting Banner + Dark Obsidian Notification Card */}
                <div className="relative bg-gradient-to-r from-[#070A10] via-[#0B1728] to-[#08111E] px-4 pt-3 pb-8 text-white">
                  <div className="flex items-start justify-between gap-2.5">
                    <div className="pt-3.5">
                      <p className="text-[12.5px] font-semibold tracking-tight text-white">
                        Good Afternoon, Paul!
                      </p>
                      <p className="mt-0.5 text-[6.5px] text-slate-400">
                        Saturday, December 25th, 2025
                      </p>
                    </div>

                    {/* Floating Obsidian Glass Notification Card */}
                    <div className="w-36 rounded-lg border border-white/10 bg-[#0A0D13]/95 p-2 shadow-xl">
                      <div className="flex items-center justify-between text-[6.5px]">
                        <span className="flex items-center gap-1 font-medium text-sky-400">
                          <span className="h-1.5 w-1.5 rounded-full bg-sky-400" />
                          Notification
                        </span>
                        <span className="inline-flex items-center text-sky-400">
                          View <ChevronRight className="h-2 w-2" />
                        </span>
                      </div>
                      <p className="mt-1.5 text-[6px] leading-snug text-slate-300">
                        Automated salary split rule executed cleanly across active vaults.
                      </p>
                      <div className="mt-2 flex items-center justify-center gap-1">
                        <span className="h-0.5 w-3 rounded-full bg-sky-400" />
                        <span className="h-0.5 w-1.5 rounded-full bg-white/25" />
                        <span className="h-0.5 w-1.5 rounded-full bg-white/25" />
                      </div>
                    </div>

                    {/* Export & Create Wallet Buttons */}
                    <div className="flex items-center gap-1.5 pt-3.5">
                      <span className="inline-flex items-center gap-1 rounded-md border border-white/15 bg-white/5 px-2 py-1 text-[6.5px] text-slate-200">
                        Export <Upload className="h-2 w-2" />
                      </span>
                      <span className="inline-flex items-center gap-1 rounded-md bg-[#279AF1] px-2 py-1 text-[6.5px] font-semibold text-white">
                        <Plus className="h-2 w-2" /> Create Wallet
                      </span>
                    </div>
                  </div>
                </div>

                {/* Overlapping 4 KPI Cards */}
                <div className="-mt-5 grid grid-cols-4 gap-2 px-3.5">
                  <div className="rounded-lg border border-slate-100 bg-white p-2 shadow-xs">
                    <p className="text-[6px] font-medium text-slate-400">Unallocated Balance</p>
                    <p className="mt-0.5 text-[10.5px] font-extrabold text-slate-900">₦850,000</p>
                    <p className="mt-1 truncate text-[5.5px] text-slate-400">
                      9043286401 • <span className="text-[#1D8BF1]">Copy</span>
                    </p>
                  </div>

                  <div className="rounded-lg border border-sky-100 bg-[#F2F8FF] p-2">
                    <div className="flex items-center justify-between">
                      <p className="text-[6px] font-medium text-slate-500">Split Allocation</p>
                      <ChevronRight className="h-2 w-2 text-slate-400" />
                    </div>
                    <p className="mt-0.5 text-[10.5px] font-extrabold text-slate-900">₦612,500</p>
                    <p className="mt-1 text-[5.5px] font-semibold text-emerald-600">
                      ▲ 72% of Salary
                    </p>
                  </div>

                  <div className="rounded-lg border border-sky-100 bg-[#F2F8FF] p-2">
                    <div className="flex items-center justify-between">
                      <p className="text-[6px] font-medium text-slate-500">Total in Wallets</p>
                      <ChevronRight className="h-2 w-2 text-slate-400" />
                    </div>
                    <p className="mt-0.5 text-[10.5px] font-extrabold text-slate-900">₦1,610,000</p>
                    <p className="mt-1 text-[5.5px] text-slate-500">Active Vaults • 4 Target</p>
                  </div>

                  <div className="rounded-lg border border-sky-100 bg-[#F2F8FF] p-2">
                    <div className="flex items-center justify-between">
                      <p className="text-[6px] font-medium text-slate-500">Next Split Run</p>
                      <ChevronRight className="h-2 w-2 text-slate-400" />
                    </div>
                    <p className="mt-0.5 text-[10.5px] font-extrabold text-slate-900">Nov 25, 2026</p>
                    <p className="mt-1 text-[5.5px] font-semibold text-rose-500">Scheduled</p>
                  </div>
                </div>

                {/* Bottom Analytics Strip: First 2 Bar Groups + Tip of 3rd Bar Group + Full Donut */}
                <div className="grid grid-cols-12 gap-2 px-3.5 pt-2 pb-1">
                  {/* Left 7 Cols: Cash Flow Bar Chart */}
                  <div className="col-span-7 rounded-lg border border-slate-100 bg-white p-2.5 pb-0">
                    <div className="flex items-center justify-between">
                      <div>
                        <p className="text-[6.5px] font-semibold text-slate-700">
                          Salary Allocation &amp; Split Cash Flow
                        </p>
                        <p className="mt-0.5 text-[9.5px] font-extrabold text-slate-900">
                          ₦850,000
                        </p>
                      </div>
                      <div className="flex items-center gap-2 text-[5.5px] text-slate-400">
                        <span className="flex items-center gap-1">
                          <span className="h-1.5 w-1.5 rounded-full bg-[#279AF1]" /> Savings
                        </span>
                        <span className="flex items-center gap-1">
                          <span className="h-1.5 w-1.5 rounded-full bg-amber-400" /> Spending
                        </span>
                      </div>
                    </div>

                    {/* Bars positioned so 1st & 2nd show clearly and only the tip of the 3rd peeks above the laptop hinge */}
                    <div className="mt-2 flex h-14 items-end justify-start gap-5 px-2">
                      {/* Group 1 (Left) */}
                      <div className="flex items-end gap-1">
                        <span className="h-10 w-2.5 rounded-t-xs bg-[#279AF1]" />
                        <span className="h-7 w-2.5 rounded-t-xs bg-sky-200" />
                      </div>
                      {/* Group 2 (Middle) */}
                      <div className="flex items-end gap-1">
                        <span className="h-12 w-2.5 rounded-t-xs bg-[#279AF1]" />
                        <span className="h-9 w-2.5 rounded-t-xs bg-sky-200" />
                      </div>
                      {/* Group 3 (Only Top Tip Visible Above Laptop Hinge) */}
                      <div className="flex items-end gap-1">
                        <span className="h-6 w-2.5 rounded-t-xs bg-[#279AF1]" />
                        <span className="h-4 w-2.5 rounded-t-xs bg-sky-200" />
                      </div>
                    </div>
                  </div>

                  {/* Right 5 Cols: Salary Partition Donut */}
                  <div className="col-span-5 rounded-lg border border-slate-100 bg-white p-2.5 pb-1">
                    <div className="flex items-center justify-between">
                      <p className="text-[6.5px] font-semibold text-slate-700">Salary Partition</p>
                      <span className="text-[5.5px] font-semibold text-[#1D8BF1]">
                        Edit Rule &gt;
                      </span>
                    </div>

                    <div className="mt-1.5 flex flex-col items-center justify-center">
                      <div
                        className="flex h-15 w-15 items-center justify-center rounded-full shadow-inner"
                        style={{
                          background:
                            'conic-gradient(#1D8BF1 0% 48%, #0F172A 48% 78%, #E2E8F0 78% 100%)',
                        }}
                      >
                        <div className="flex h-9 w-9 flex-col items-center justify-center rounded-full bg-white text-center">
                          <span className="text-[4.5px] text-slate-400">Remaining</span>
                          <span className="text-[6.5px] font-extrabold text-slate-900">
                            ₦237,500
                          </span>
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>

            {/* Sleek Space-Gray MacBook Pro Unibody Base Extending Left Directly Along Table Edge */}
            <div
              className="relative z-30 -mt-5 -ml-[12%] h-5 w-[108%] origin-bottom-left rounded-l-xl rounded-r-lg border-t border-r-4 border-t-white/25 border-r-[#3A404A] bg-gradient-to-b from-[#494E56] via-[#2B2F35] to-[#14161A] shadow-[-12px_12px_24px_rgba(0,0,0,0.95)]"
              style={{
                transform: 'rotateY(-13deg) rotateZ(-2.8deg)',
              }}
            >
              {/* Subtle Side Port & Rubber Foot Detail */}
              <div className="absolute top-1.5 left-10 flex items-center gap-2">
                <span className="h-1.5 w-4 rounded-full bg-[#111317] ring-1 ring-white/10" />
                <span className="h-1.5 w-4 rounded-full bg-[#111317] ring-1 ring-white/10" />
              </div>
              <div className="absolute -bottom-1 left-7 h-1.5 w-8 rounded-b-full bg-[#090A0D]" />
            </div>
          </div>
        </div>
      </main>

      {/* Architectural Studio Table Surface Flush Directly Under the Laptop Base */}
      <div
        className="pointer-events-none absolute right-[-6%] bottom-[-24px] left-[-6%] z-10 h-[292px] origin-bottom-left -rotate-[3.6deg] border-t border-white/15 bg-gradient-to-b from-[#1B1F26] via-[#0E1115] to-[#050608] shadow-[0_-20px_50px_rgba(0,0,0,0.9)]"
        aria-hidden="true"
      />

      {/* MODAL 1: Welcome Back! Login Modal */}
      {modal === 'LOGIN' && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/65 p-4 backdrop-blur-sm">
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

      {/* MODAL 2: Create an Account Modal */}
      {modal === 'REGISTER' && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/65 p-4 backdrop-blur-sm">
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

              <div>
                <label className="block text-xs font-medium text-slate-700">Confirm Password</label>
                <input
                  type="password"
                  required
                  value={confirmPassword}
                  onChange={(e) => setConfirmPassword(e.target.value)}
                  placeholder="Re-enter your password"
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

      {/* MODAL 3: Please Check Your Email Verification Modal */}
      {modal === 'VERIFY_EMAIL' && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/65 p-4 backdrop-blur-sm">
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
              We&apos;ve sent a 6-digit code to{' '}
              <span className="font-medium text-slate-700">
                {verifyEmailAddress || displayEmail}
              </span>
            </p>

            {!emailSent && (
              <div className="mt-4 rounded-xl bg-rose-50 px-3.5 py-2.5 text-left text-[11px] text-rose-700">
                We could not send the verification email. Use &quot;Resend&quot; below, or contact support if it keeps failing.
              </div>
            )}

            {devOtp && (
              <div className="mt-4 rounded-xl bg-amber-50 px-3.5 py-2.5 text-left text-[11px] text-amber-800">
                <span className="font-semibold">Development code:</span> {devOtp}
              </div>
            )}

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
                    onKeyDown={(e) => handleOtpKeyDown(idx, e)}
                    onPaste={handleOtpPaste}
                    autoComplete="one-time-code"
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
                  onClick={handleResend}
                  disabled={resendIn > 0 || resending}
                  className="font-medium text-slate-600 underline disabled:cursor-not-allowed disabled:text-slate-400 disabled:no-underline"
                >
                  {resending
                    ? 'Sending…'
                    : resendIn > 0
                      ? `Resend in ${resendIn}s`
                      : 'Click to resend'}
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

      {/* MODAL 4: Welcome to PaySplit Celebratory Modal */}
      {modal === 'WELCOME' && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/65 p-4 backdrop-blur-sm">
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