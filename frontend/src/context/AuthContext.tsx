import React, { createContext, useContext, useEffect, useState } from 'react';
import { apiFetch, getStoredToken, setStoredToken } from '../lib/api';

export interface CurrentUser {
  id: string;
  email: string;
  role: 'CUSTOMER' | 'ADMIN';
  first_name: string;
  last_name: string;
  email_verified: boolean;
  country_code?: string | null;
  phone_e164?: string | null;
  expected_salary_day?: number | null;
}

interface AuthContextValue {
  user: CurrentUser | null;
  loading: boolean;
  loginWithToken: (token: string, userData?: CurrentUser) => Promise<void>;
  refreshUser: () => Promise<void>;
  logout: () => void;
}

const AuthContext = createContext<AuthContextValue | undefined>(undefined);

export const AuthProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [user, setUser] = useState<CurrentUser | null>(null);
  const [loading, setLoading] = useState<boolean>(true);

  const refreshUser = async () => {
    const token = getStoredToken();
    if (!token) {
      setUser(null);
      setLoading(false);
      return;
    }
    try {
      const me = await apiFetch<CurrentUser>('/api/v1/me');
      setUser(me);
    } catch {
      setStoredToken(null);
      setUser(null);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void refreshUser();
  }, []);

  const loginWithToken = async (token: string, userData?: CurrentUser) => {
    setStoredToken(token);
    if (userData) {
      setUser(userData);
      setLoading(false);
    } else {
      await refreshUser();
    }
  };

  const logout = () => {
    setStoredToken(null);
    setUser(null);
  };

  return (
    <AuthContext.Provider value={{ user, loading, loginWithToken, refreshUser, logout }}>
      {children}
    </AuthContext.Provider>
  );
};

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAuth must be used inside AuthProvider');
  return ctx;
}