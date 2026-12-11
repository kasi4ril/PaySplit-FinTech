import React from 'react';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { AuthProvider, useAuth } from './context/AuthContext';
import { LoginPage, OnboardingKycPage, RegisterPage } from './pages/auth/AuthPages';
import { CustomerDashboardPage } from './pages/customer/CustomerDashboardPage';
import { SplitRulesPage } from './pages/customer/SplitRulesPage';
import { TransactionsPage } from './pages/customer/TransactionsPage';
import { DestinationsPage } from './pages/customer/DestinationsPage';
import { WalletDetailPage } from './pages/customer/WalletDetailPage';
import { BeneficiaryDetailPage } from './pages/customer/BeneficiaryDetailPage';
import { AdminOverviewPage } from './pages/admin/AdminOverviewPage';
import { ManageUsersPage } from './pages/admin/ManageUsersPage';
import { AdminUserDetailPage } from './pages/admin/AdminUserDetailPage';
import { CompleteKycPage } from './pages/customer/CompleteKycPage';

const ProtectedRoute: React.FC<{
  children: React.ReactNode;
  requireAdmin?: boolean;
}> = ({ children, requireAdmin }) => {
  const { user, loading } = useAuth();
  if (loading) {
    return (
      <div className="flex min-h-screen items-center justify-center text-xs text-slate-400">
        Loading PaySplit...
      </div>
    );
  }
  if (!user) return <Navigate to="/login" replace />;
  if (requireAdmin && user.role !== 'ADMIN') return <Navigate to="/dashboard" replace />;
  return <>{children}</>;
};

export function App() {
  return (
    <AuthProvider>
      <BrowserRouter>
        <Routes>
          <Route path="/" element={<Navigate to="/login" replace />} />
          <Route path="/login" element={<LoginPage />} />
          <Route path="/register" element={<RegisterPage />} />
          <Route
            path="/verify-email"
            element={
              <ProtectedRoute>
                <OnboardingKycPage />
              </ProtectedRoute>
            }
          />

          {/* Customer Portal */}
          <Route
            path="/dashboard"
            element={
              <ProtectedRoute>
                <CustomerDashboardPage />
              </ProtectedRoute>
            }
          />
          <Route
            path="/split-rules"
            element={
              <ProtectedRoute>
                <SplitRulesPage />
              </ProtectedRoute>
            }
          />
          <Route
            path="/transactions"
            element={
              <ProtectedRoute>
                <TransactionsPage />
              </ProtectedRoute>
            }
          />
          <Route
            path="/destinations"
            element={
              <ProtectedRoute>
                <DestinationsPage />
              </ProtectedRoute>
            }
          />
          <Route
            path="/destinations/wallets/:walletId"
            element={
              <ProtectedRoute>
                <WalletDetailPage />
              </ProtectedRoute>
            }
          />
          <Route
            path="/destinations/beneficiaries/:beneficiaryId"
            element={
              <ProtectedRoute>
                <BeneficiaryDetailPage />
              </ProtectedRoute>
            }
          />

          {/* Admin Console */}
          <Route
            path="/admin/overview"
            element={
              <ProtectedRoute requireAdmin>
                <AdminOverviewPage />
              </ProtectedRoute>
            }
          />
          <Route
            path="/admin/users"
            element={
              <ProtectedRoute requireAdmin>
                <ManageUsersPage />
              </ProtectedRoute>
            }
          />
          <Route
            path="/admin/users/:userId"
            element={
              <ProtectedRoute requireAdmin>
                <AdminUserDetailPage />
              </ProtectedRoute>
            }
          />
          <Route path="/admin/settings" element={<Navigate to="/admin/overview" replace />} />
          <Route path="/settings" element={<Navigate to="/dashboard" replace />} />
        </Routes>
      </BrowserRouter>
    </AuthProvider>

            <Route
            path="/kyc"
            element={
              <ProtectedRoute>
                <CompleteKycPage />
              </ProtectedRoute>
            }
          />
  );
}

export default App;