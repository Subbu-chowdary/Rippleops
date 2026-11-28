import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { API, authHeaders } from "./api";

export type AuthUser = {
  id: string;
  org_id: string;
  email: string;
  name: string;
  role: string;
};

type AuthState = {
  token: string | null;
  user: AuthUser | null;
  org: { id: string; name: string; slug: string } | null;
  inviteToShare: string | null;
  loading: boolean;
  login: (email: string, password: string) => Promise<void>;
  register: (input: {
    email: string;
    password: string;
    name: string;
    invite_code: string;
  }) => Promise<{ invite_code_to_share?: string; message?: string }>;
  logout: () => void;
  isAdmin: boolean;
};

const AuthCtx = createContext<AuthState | null>(null);
const KEY = "rippleops.auth";

export function AuthProvider({ children }: { children: ReactNode }) {
  const [token, setToken] = useState<string | null>(null);
  const [user, setUser] = useState<AuthUser | null>(null);
  const [org, setOrg] = useState<AuthState["org"]>(null);
  const [inviteToShare, setInviteToShare] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    async function boot() {
      try {
        const raw = localStorage.getItem(KEY);
        if (!raw) {
          if (!cancelled) setLoading(false);
          return;
        }
        const parsed = JSON.parse(raw) as { token: string; user: AuthUser; org: AuthState["org"] };
        setToken(parsed.token);
        setUser(parsed.user);
        setOrg(parsed.org);
        // Refresh org display name from server (e.g. Demo → Workspace rename).
        try {
          const r = await fetch(`${API}/api/auth/me`, {
            headers: { Authorization: `Bearer ${parsed.token}` },
          });
          if (r.ok) {
            const data = await r.json();
            if (data.user && data.org && !cancelled) {
              const next = { token: parsed.token, user: data.user as AuthUser, org: data.org as AuthState["org"] };
              setToken(next.token);
              setUser(next.user);
              setOrg(next.org);
              localStorage.setItem(KEY, JSON.stringify(next));
            }
          }
        } catch {
          /* keep cached session */
        }
      } catch {
        localStorage.removeItem(KEY);
      } finally {
        if (!cancelled) setLoading(false);
      }
    }
    void boot();
    return () => {
      cancelled = true;
    };
  }, []);

  function persist(next: { token: string; user: AuthUser; org: AuthState["org"] }) {
    setToken(next.token);
    setUser(next.user);
    setOrg(next.org);
    localStorage.setItem(KEY, JSON.stringify(next));
  }

  async function login(email: string, password: string) {
    const r = await fetch(`${API}/api/auth/login`, {
      method: "POST",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify({ email, password }),
    });
    if (!r.ok) throw new Error(await r.text());
    const data = await r.json();
    persist({ token: data.token, user: data.user, org: data.org });
  }

  async function register(input: {
    email: string;
    password: string;
    name: string;
    invite_code: string;
  }) {
    const r = await fetch(`${API}/api/auth/register`, {
      method: "POST",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify(input),
    });
    if (!r.ok) throw new Error(await r.text());
    const data = await r.json();
    persist({ token: data.token, user: data.user, org: data.org });
    const share = data.invite_code_to_share || null;
    setInviteToShare(share);
    return { invite_code_to_share: share || undefined, message: data.message as string | undefined };
  }

  function logout() {
    setToken(null);
    setUser(null);
    setOrg(null);
    setInviteToShare(null);
    localStorage.removeItem(KEY);
  }

  const value = useMemo(
    () => ({
      token,
      user,
      org,
      inviteToShare,
      loading,
      login,
      register,
      logout,
      isAdmin: user?.role === "admin",
    }),
    [token, user, org, inviteToShare, loading],
  );

  return <AuthCtx.Provider value={value}>{children}</AuthCtx.Provider>;
}

export function useAuth() {
  const ctx = useContext(AuthCtx);
  if (!ctx) throw new Error("useAuth outside provider");
  return ctx;
}
