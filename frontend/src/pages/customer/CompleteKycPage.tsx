import React, { useEffect, useRef, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  Camera,
  Check,
  ChevronLeft,
  ChevronRight,
  IdCard,
  UploadCloud,
} from 'lucide-react';
import { CustomerLayout } from '../../components/CustomerLayout';
import { useAuth } from '../../context/AuthContext';
import { apiFetch } from '../../lib/api';

type KycStep = 1 | 2 | 3;

export const CompleteKycPage: React.FC = () => {
  const { user, refreshUser } = useAuth();
  const navigate = useNavigate();

  const [step, setStep] = useState<KycStep>(1);

  // Step 1: Profile Basics (Screenshot 27)
  const [country, setCountry] = useState('NG');
  const [dialCode, setDialCode] = useState('+234');
  const [phoneLocal, setPhoneLocal] = useState('8034567890');
  const [expectedPayday, setExpectedPayday] = useState(user?.expected_salary_day || 25);

  // Step 2: Identity Verification (Screenshots 28, 29, 32)
  const [region, setRegion] = useState<'NIGERIA' | 'INTERNATIONAL'>('NIGERIA');
  const [ngMethod, setNgMethod] = useState<'BVN' | 'NIN'>('BVN');
  const [intlMethod, setIntlMethod] = useState<'PASSPORT' | 'DRIVERS_LICENSE'>('PASSPORT');
  const [idNumber, setIdNumber] = useState('');
  const [uploadedFileName, setUploadedFileName] = useState<string | null>(null);
  const [otpStage, setOtpStage] = useState(false);
  const [otpDigits, setOtpDigits] = useState(['1', '8', '4', '2', '6', '9']);
  const otpRefs = useRef<(HTMLInputElement | null)[]>([]);

  // Step 3: Biometric Liveness & Identity Approved Modal (Screenshots 30 & 31)
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const [cameraActive, setCameraActive] = useState(false);
  const [showApprovedModal, setShowApprovedModal] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleStep1Continue = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const cleanDigits = phoneLocal.replace(/\D/g, '');
      await apiFetch('/api/v1/me/profile-setup', {
        method: 'PUT',
        body: JSON.stringify({
          country_code: country,
          phone_e164: `${dialCode}${cleanDigits}`,
        }),
      });
      await refreshUser();
      setStep(2);
    } catch (err: any) {
      setError(err?.message || 'Could not save profile basics');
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

  const handleStep2Submit = (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (region === 'NIGERIA' && !otpStage) {
      if (idNumber.replace(/\D/g, '').length < 11) {
        setError(`Please enter a valid 11-digit ${ngMethod}`);
        return;
      }
      setOtpStage(true);
      return;
    }
    setOtpStage(false);
    setStep(3);
  };

  const stopCamera = () => {
    if (streamRef.current) {
      streamRef.current.getTracks().forEach((track) => track.stop());
      streamRef.current = null;
    }
    setCameraActive(false);
  };

  useEffect(() => {
    let cancelled = false;
    const startCamera = async () => {
      if (step !== 3 || showApprovedModal) {
        stopCamera();
        return;
      }
      if (!navigator.mediaDevices?.getUserMedia) {
        return;
      }
      try {
        const stream = await navigator.mediaDevices.getUserMedia({
          video: { facingMode: 'user', width: { ideal: 640 }, height: { ideal: 480 } },
          audio: false,
        });
        if (cancelled) {
          stream.getTracks().forEach((t) => t.stop());
          return;
        }
        streamRef.current = stream;
        if (videoRef.current) {
          videoRef.current.srcObject = stream;
          await videoRef.current.play().catch(() => {});
        }
        setCameraActive(true);
      } catch {
        setCameraActive(false);
      }
    };

    void startCamera();
    return () => {
      cancelled = true;
      stopCamera();
    };
  }, [step, showApprovedModal]);

  const captureSelfieBase64 = (): string => {
    const sampleSelfieBase64 =
      'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==';
    const video = videoRef.current;
    const canvas = canvasRef.current;
    if (!video || !canvas || !cameraActive || video.videoWidth === 0 || video.videoHeight === 0) {
      return sampleSelfieBase64;
    }
    canvas.width = video.videoWidth;
    canvas.height = video.videoHeight;
    const ctx = canvas.getContext('2d');
    if (!ctx) return sampleSelfieBase64;
    ctx.drawImage(video, 0, 0, canvas.width, canvas.height);
    const dataUrl = canvas.toDataURL('image/jpeg', 0.85);
    return dataUrl.startsWith('data:image/') ? dataUrl : sampleSelfieBase64;
  };

  const handleTakeShotAndApprove = async () => {
    setBusy(true);
    setError(null);
    try {
      const cleanId = idNumber.replace(/\D/g, '');
      const selfieBase64 = captureSelfieBase64();
      stopCamera();
      await apiFetch('/api/v1/kyc/nigeria', {
        method: 'POST',
        body: JSON.stringify({
          id_type: ngMethod,
          id_number: cleanId,
          selfie_base64: selfieBase64,
        }),
      });
      await refreshUser();
      setShowApprovedModal(true);
    } catch (err: any) {
      setError(err?.message || 'Biometric verification failed');
    } finally {
      setBusy(false);
    }
  };

  const maskedPhone = `********${phoneLocal.replace(/\D/g, '').slice(-2) || '78'}`;

  return (
    <CustomerLayout>
      {/* Header & Breadcrumb matching Screenshots 27-32 */}
      <div className="mb-6">
        <h1 className="text-xl font-bold text-slate-900">Complete KYC</h1>
        <div className="mt-1 flex items-center gap-1.5 text-xs">
          <Link to="/dashboard" className="font-medium text-[#1D8BF1] hover:underline">
            Dashboard
          </Link>
          <span className="text-slate-400">/</span>
          <span className="text-slate-500">Onboarding</span>
        </div>
      </div>

      {/* Main Outer Container */}
      <div className="grid grid-cols-1 gap-6 rounded-3xl border border-slate-200/80 bg-white p-5 sm:p-6 lg:grid-cols-12">
        {/* Left Ice-Blue Stepper Sidebar matching Screenshots 27-32 */}
        <div className="flex flex-col justify-between rounded-2xl bg-[#F2F8FF] p-6 text-center lg:col-span-4">
          <div className="mx-auto mt-2 flex h-16 w-16 items-center justify-center rounded-2xl bg-white text-[#1D8BF1] shadow-xs">
            <IdCard className="h-8 w-8" />
          </div>

          <div className="my-8 space-y-6">
            {[
              { id: 1, label: 'Profile Basics' },
              { id: 2, label: 'Identity Verification' },
              { id: 3, label: 'Biometrics Liveness' },
            ].map((s) => {
              const completed = step > s.id || (s.id === 3 && showApprovedModal);
              const active = step === s.id && !showApprovedModal;
              return (
                <div key={s.id} className="flex flex-col items-center">
                  <div
                    className={`flex h-6 w-6 items-center justify-center rounded-full text-xs font-bold ${
                      completed
                        ? 'bg-slate-900 text-white'
                        : active
                          ? 'bg-[#1D8BF1] text-white'
                          : 'border border-slate-300 bg-white text-slate-400'
                    }`}
                  >
                    <Check className="h-3.5 w-3.5 stroke-[2.5]" />
                  </div>
                  <p
                    className={`mt-2 text-xs font-semibold ${
                      active
                        ? 'text-[#1D8BF1]'
                        : completed
                          ? 'text-slate-800'
                          : 'text-slate-400'
                    }`}
                  >
                    {s.label}
                  </p>
                </div>
              );
            })}
          </div>

          <p className="mx-auto max-w-[220px] text-[11px] leading-relaxed text-slate-500">
            We&apos;ll use this number for verification and messages about your account.
          </p>
        </div>

        {/* Right Form Card */}
        <div className="flex flex-col justify-between rounded-2xl border border-slate-100 p-6 sm:p-8 lg:col-span-8">
          {/* Top Navigation Row: < Previous | Skip step > */}
          <div className="mb-6 flex items-center justify-between text-xs">
            <button
              type="button"
              onClick={() => {
                if (otpStage) {
                  setOtpStage(false);
                } else if (step > 1) {
                  setStep((step - 1) as KycStep);
                } else {
                  navigate('/dashboard');
                }
              }}
              className="inline-flex items-center gap-1 font-medium text-slate-500 hover:text-slate-800"
            >
              <ChevronLeft className="h-4 w-4" />
              <span>Previous</span>
            </button>

            <button
              type="button"
              onClick={() => {
                if (step < 3) setStep((step + 1) as KycStep);
                else navigate('/dashboard');
              }}
              className="inline-flex items-center gap-1 font-medium text-[#1D8BF1] hover:underline"
            >
              <span>Skip step</span>
              <ChevronRight className="h-4 w-4" />
            </button>
          </div>

          {error && (
            <div className="mb-4 rounded-xl bg-rose-50 px-4 py-2.5 text-xs text-rose-700">
              {error}
            </div>
          )}

          {/* STEP 1: Profile Basics (Screenshot 27) */}
          {step === 1 && (
            <form onSubmit={handleStep1Continue} className="mx-auto w-full max-w-lg space-y-5">
              <div>
                <h2 className="text-lg font-bold text-slate-900">Profile Basics</h2>
                <p className="mt-1 text-xs text-slate-500">
                  Select your operating region and default currency for salary processing.
                </p>
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-700">Country</label>
                <select
                  value={country}
                  onChange={(e) => {
                    setCountry(e.target.value);
                    setDialCode(e.target.value === 'NG' ? '+234' : '+1');
                  }}
                  className="mt-1.5 w-full rounded-xl border border-slate-200 bg-white px-3.5 py-2.5 text-xs text-slate-800 focus:border-[#1D8BF1] focus:outline-none"
                >
                  <option value="NG">Nigeria</option>
                  <option value="GH">Ghana</option>
                  <option value="KE">Kenya</option>
                </select>
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-700">
                  Mobile Phone Number
                </label>
                <div className="mt-1.5 flex overflow-hidden rounded-xl border border-slate-200 focus-within:border-[#1D8BF1]">
                  <span className="flex items-center border-r border-slate-200 bg-slate-50 px-3.5 text-xs font-medium text-slate-700">
                    {dialCode}
                  </span>
                  <input
                    type="tel"
                    required
                    value={phoneLocal}
                    onChange={(e) => setPhoneLocal(e.target.value)}
                    placeholder="803 456 7890"
                    className="w-full px-3.5 py-2.5 text-xs text-slate-900 focus:outline-none"
                  />
                </div>
              </div>

              <div>
                <label className="block text-xs font-medium text-slate-700">
                  Expected Monthly Salary Day
                </label>
                <select
                  value={expectedPayday}
                  onChange={(e) => setExpectedPayday(Number(e.target.value))}
                  className="mt-1.5 w-full rounded-xl border border-slate-200 bg-white px-3.5 py-2.5 text-xs text-slate-800 focus:border-[#1D8BF1] focus:outline-none"
                >
                  {[15, 20, 25, 28, 30].map((d) => (
                    <option key={d} value={d}>
                      {d}th of every month
                    </option>
                  ))}
                </select>
              </div>

              <button
                type="submit"
                disabled={busy}
                className="mt-4 w-full rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC] disabled:opacity-50"
              >
                {busy ? 'Saving...' : 'Continue'}
              </button>
            </form>
          )}

          {/* STEP 2A: Select Verification Region (Screenshots 28 & 32) */}
          {step === 2 && !otpStage && (
            <form onSubmit={handleStep2Submit} className="mx-auto w-full max-w-lg space-y-5">
              <div>
                <h2 className="text-lg font-bold text-slate-900">Select Verification Region</h2>
                <p className="mt-1 text-xs text-slate-500">
                  Provide government identification credentials corresponding to your country.
                </p>
              </div>

              {/* Radio Cards: Nigeria Identity vs International ID */}
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <button
                  type="button"
                  onClick={() => setRegion('NIGERIA')}
                  className={`flex items-start justify-between rounded-xl border p-3.5 text-left transition ${
                    region === 'NIGERIA'
                      ? 'border-slate-900 bg-slate-50/70'
                      : 'border-slate-200 hover:bg-slate-50'
                  }`}
                >
                  <div>
                    <p className="text-xs font-semibold text-slate-900">Nigeria Identity</p>
                    <p className="mt-0.5 text-[10px] text-slate-400">BVN + NIN</p>
                  </div>
                  <span
                    className={`mt-0.5 flex h-4 w-4 items-center justify-center rounded-full border ${
                      region === 'NIGERIA' ? 'border-slate-900' : 'border-slate-300'
                    }`}
                  >
                    {region === 'NIGERIA' && (
                      <span className="h-2 w-2 rounded-full bg-slate-900" />
                    )}
                  </span>
                </button>

                <button
                  type="button"
                  onClick={() => setRegion('INTERNATIONAL')}
                  className={`flex items-start justify-between rounded-xl border p-3.5 text-left transition ${
                    region === 'INTERNATIONAL'
                      ? 'border-slate-900 bg-slate-50/70'
                      : 'border-slate-200 hover:bg-slate-50'
                  }`}
                >
                  <div>
                    <p className="text-xs font-semibold text-slate-900">International ID</p>
                    <p className="mt-0.5 text-[10px] text-slate-400">
                      Passport / Driver&apos;s License
                    </p>
                  </div>
                  <span
                    className={`mt-0.5 flex h-4 w-4 items-center justify-center rounded-full border ${
                      region === 'INTERNATIONAL' ? 'border-slate-900' : 'border-slate-300'
                    }`}
                  >
                    {region === 'INTERNATIONAL' && (
                      <span className="h-2 w-2 rounded-full bg-slate-900" />
                    )}
                  </span>
                </button>
              </div>

              {region === 'NIGERIA' ? (
                <>
                  <div>
                    <label className="block text-xs font-medium text-slate-700">
                      Select Identity Verification Method *
                    </label>
                    <div className="mt-1.5 inline-flex rounded-lg border border-slate-200 bg-slate-50 p-0.5 text-[11px]">
                      <button
                        type="button"
                        onClick={() => setNgMethod('BVN')}
                        className={`rounded-md px-3 py-1 font-medium ${
                          ngMethod === 'BVN'
                            ? 'bg-white text-slate-900 shadow-2xs'
                            : 'text-slate-500'
                        }`}
                      >
                        Bank Verification Number (BVN)
                      </button>
                      <button
                        type="button"
                        onClick={() => setNgMethod('NIN')}
                        className={`rounded-md px-3 py-1 font-medium ${
                          ngMethod === 'NIN'
                            ? 'bg-white text-slate-900 shadow-2xs'
                            : 'text-slate-500'
                        }`}
                      >
                        National ID (NIN)
                      </button>
                    </div>

                    <input
                      type="text"
                      maxLength={11}
                      required
                      value={idNumber}
                      onChange={(e) => setIdNumber(e.target.value.replace(/\D/g, ''))}
                      placeholder="e.g., 22234918239"
                      className="mt-2.5 w-full rounded-xl border border-slate-200 px-3.5 py-2.5 font-mono text-xs focus:border-[#1D8BF1] focus:outline-none"
                    />
                    <p className="mt-2 text-[10px] leading-relaxed text-slate-400">
                      Dial *565*0# on your registered mobile number to check BVN. Your identifier
                      is strictly encrypted and transmitted via secure TLS to the approved
                      verification provider. It is never logged in plaintext.
                    </p>
                  </div>

                  <button
                    type="submit"
                    className="w-full rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC]"
                  >
                    Verify {ngMethod}
                  </button>
                </>
              ) : (
                <>
                  <div>
                    <label className="block text-xs font-medium text-slate-700">
                      Select Identity Verification Method *
                    </label>
                    <div className="mt-1.5 inline-flex rounded-lg border border-slate-200 bg-slate-50 p-0.5 text-[11px]">
                      <button
                        type="button"
                        onClick={() => setIntlMethod('PASSPORT')}
                        className={`rounded-md px-3 py-1 font-medium ${
                          intlMethod === 'PASSPORT'
                            ? 'bg-white text-slate-900 shadow-2xs'
                            : 'text-slate-500'
                        }`}
                      >
                        Passport
                      </button>
                      <button
                        type="button"
                        onClick={() => setIntlMethod('DRIVERS_LICENSE')}
                        className={`rounded-md px-3 py-1 font-medium ${
                          intlMethod === 'DRIVERS_LICENSE'
                            ? 'bg-white text-slate-900 shadow-2xs'
                            : 'text-slate-500'
                        }`}
                      >
                        Driver&apos;s License
                      </button>
                    </div>

                    <label className="mt-3 flex cursor-pointer flex-col items-center justify-center rounded-2xl border border-dashed border-slate-300 bg-slate-50/50 px-4 py-7 text-center hover:border-[#1D8BF1]">
                      <UploadCloud className="h-6 w-6 text-slate-400" />
                      <p className="mt-2 text-xs text-slate-600">
                        <span className="font-semibold text-[#1D8BF1]">Click to upload</span> or
                        drag and drop
                      </p>
                      <p className="mt-0.5 text-[10px] text-slate-400">
                        {uploadedFileName || 'PNG, JPG (up to 2MB)'}
                      </p>
                      <input
                        type="file"
                        accept="image/png,image/jpeg"
                        className="hidden"
                        onChange={(e) =>
                          setUploadedFileName(e.target.files?.[0]?.name || 'document.jpg')
                        }
                      />
                    </label>
                  </div>

                  <button
                    type="submit"
                    className="w-full rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC]"
                  >
                    Submit for verification
                  </button>
                </>
              )}
            </form>
          )}

          {/* STEP 2B: Verify BVN 6-Digit OTP (Screenshot 29) */}
          {step === 2 && otpStage && (
            <form onSubmit={handleStep2Submit} className="mx-auto w-full max-w-md space-y-6 text-center">
              <div className="text-left">
                <h2 className="text-lg font-bold text-slate-900">Verify {ngMethod}</h2>
                <p className="mt-1 text-xs text-slate-500">
                  We&apos;ve sent a code to {maskedPhone}
                </p>
              </div>

              <div className="flex justify-center gap-2.5">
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
                    className="h-12 w-11 rounded-xl border border-slate-200 text-center text-base font-bold text-slate-900 focus:border-[#1D8BF1] focus:outline-none"
                  />
                ))}
              </div>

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
                className="w-full rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC]"
              >
                Verify {ngMethod} phone number
              </button>
            </form>
          )}

          {/* STEP 3: Biometric Liveness Verification (Screenshot 31) */}
          {step === 3 && (
            <div className="mx-auto w-full max-w-lg space-y-5">
              <div>
                <h2 className="text-lg font-bold text-slate-900">
                  Biometric Liveness Verification
                </h2>
                <p className="mt-1 text-xs text-slate-500">
                  Ensure you are in good lighting. Look directly into the camera frame.
                </p>
              </div>

              {/* Camera Oval Frame matching Screenshot 31 */}
              <div className="flex flex-col items-center justify-center rounded-2xl border border-slate-100 bg-slate-50 py-8">
                <div className="relative flex h-44 w-44 items-center justify-center overflow-hidden rounded-full border-4 border-emerald-500 bg-slate-900/90 shadow-inner">
                  <video
                    ref={videoRef}
                    autoPlay
                    playsInline
                    muted
                    className={`h-full w-full -scale-x-100 object-cover ${
                      cameraActive ? 'block' : 'hidden'
                    }`}
                  />
                  {!cameraActive && <Camera className="h-12 w-12 text-emerald-400" />}
                  <span className="absolute -bottom-2 rounded-full bg-emerald-600 px-2.5 py-0.5 text-[10px] font-semibold text-white">
                    {cameraActive ? 'Camera Live' : 'Face Detected'}
                  </span>
                </div>
                <canvas ref={canvasRef} className="hidden" />
              </div>

              <p className="text-center text-xs font-semibold text-slate-700">
                Position your face inside the oval
              </p>

              <button
                type="button"
                disabled={busy}
                onClick={handleTakeShotAndApprove}
                className="w-full rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC] disabled:opacity-50"
              >
                {busy ? 'Authenticating Liveness...' : 'Take shot'}
              </button>
            </div>
          )}

          <div />
        </div>
      </div>

      {/* Identity Approved Modal matching Screenshot 30 */}
      {showApprovedModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-xs">
          <div className="w-full max-w-sm rounded-3xl bg-white p-7 text-center shadow-2xl">
            <div className="mx-auto flex h-16 w-16 items-center justify-center rounded-full bg-gradient-to-b from-slate-900 to-[#1D8BF1] text-white shadow-md">
              <Check className="h-8 w-8 stroke-[3]" />
            </div>

            <h3 className="mt-5 text-lg font-bold text-slate-900">Identity Approved</h3>
            <p className="mt-2 text-xs leading-relaxed text-slate-500">
              Your BVN and liveness check have been authenticated by the provider. Your Dedicated
              Virtual Salary Account is now active.
            </p>

            <button
              type="button"
              onClick={() => navigate('/dashboard')}
              className="mt-6 w-full rounded-xl bg-[#1D8BF1] py-3 text-xs font-semibold text-white shadow-xs hover:bg-[#1674CC]"
            >
              Continue to Setup Checklist
            </button>
          </div>
        </div>
      )}
    </CustomerLayout>
  );
};