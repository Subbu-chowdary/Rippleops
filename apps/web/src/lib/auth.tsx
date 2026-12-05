import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { API, authHeaders } from "./api";
import { legacyCapabilities, needsConsole, parseCapabilities, type Capability } from "./capabilities";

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
  /** What the person may do, from the server (live); the server enforces it, the app only shows the right screens. */
  capabilities: Capability[];
  can: (c: Capability) => boolean;
  /** True when the person needs the console; false means the voice-only app. */
  console: boolean;
  /** Kept for screens that ask "may manage people"; prefer can(...). */
  isAdmin: boolean;
};

type Session = { token: string; user: AuthUser; org: AuthState["org"]; capabilities?: Capability[] };

const AuthCtx = createContext<AuthState | null>(null);
const KEY = "rippleops.auth";

export function AuthProvider({ children }: { children: ReactNode }) {
  const [token, setToken] = useState<string | null>(null);
  const [user, setUser] = useState<AuthUser | null>(null);
  const [org, setOrg] = useState<AuthState["org"]>(null);
  const [inviteToShare, setInviteToShare] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [capabilities, setCapabilities] = useState<Capability[]>([]);

  /** Asks the server what this person may do now. An admin may have changed it since the last sign-in. */
  async function refreshMe(session: Session, cancelled = () => false) {
    try {
      const r = await fetch(`${API}/api/auth/me`, { headers: { Authorization: `Bearer ${session.token}` } });
      if (!r.ok) return;
      const data = await r.json();
      if (cancelled() || !data.user || !data.org) return;
      const next: Session = {
        token: session.token,
        user: data.user as AuthUser,
        org: data.org as AuthState["org"],
        capabilities: Array.isArray(data.capabilities) ? parseCapabilities(data.capabilities) : legacyCapabilities((data.user as AuthUser).role),
      };
      persist(next);
    } catch {
      /* keep the cached session */
    }
  }

  useEffect(() => {
    let cancelled = false;
    async function boot() {
      try {
        const raw = localStorage.getItem(KEY);
        if (!raw) {
          if (!cancelled) setLoading(false);
          return;
        }
        const parsed = JSON.parse(raw) as Session;
        setToken(parsed.token);
        setUser(parsed.user);
        setOrg(parsed.org);
        setCapabilities(parsed.capabilities ? parseCapabilities(parsed.capabilities) : legacyCapabilities(parsed.user?.role));
        await refreshMe(parsed, () => cancelled);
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

  function persist(next: Session) {
    const caps = next.capabilities ?? legacyCapabilities(next.user?.role);
    setToken(next.token);
    setUser(next.user);
    setOrg(next.org);
    setCapabilities(caps);
    localStorage.setItem(KEY, JSON.stringify({ ...next, capabilities: caps }));
  }

  async function login(email: string, password: string) {
    const r = await fetch(`${API}/api/auth/login`, {
      method: "POST",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify({ email, password }),
    });
    if (!r.ok) throw new Error(await r.text());
    const data = await r.json();
    const session: Session = { token: data.token, user: data.user, org: data.org };
    persist(session);
    await refreshMe(session);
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
    const session: Session = { token: data.token, user: data.user, org: data.org };
    persist(session);
    await refreshMe(session);
    const share = data.invite_code_to_share || null;
    setInviteToShare(share);
    return { invite_code_to_share: share || undefined, message: data.message as string | undefined };
  }

  function logout() {
    setToken(null);
    setUser(null);
    setOrg(null);
    setInviteToShare(null);
    setCapabilities([]);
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
      capabilities,
      can: (c: Capability) => capabilities.includes(c),
      console: needsConsole(capabilities),
      isAdmin: capabilities.includes("members_manage"),
    }),
    [token, user, org, inviteToShare, loading, capabilities],
  );

  return <AuthCtx.Provider value={value}>{children}</AuthCtx.Provider>;
}

export function useAuth() {
  const ctx = useContext(AuthCtx);
  if (!ctx) throw new Error("useAuth outside provider");
  return ctx;
}
