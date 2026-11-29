import { useState, type FormEvent } from "react";
import { Link, Navigate, useNavigate } from "react-router-dom";
import { useAuth } from "../lib/auth";
import { describeError } from "../lib/errors";

export function Register() {
  const { register, token, loading } = useAuth();
  const nav = useNavigate();
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [invite, setInvite] = useState("");
  const [shareCode, setShareCode] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  if (!loading && token && !shareCode) return <Navigate to="/app/ask" replace />;

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const res = await register({
        name,
        email,
        password,
        invite_code: invite,
      });
      setShareCode(res.invite_code_to_share || null);
      setMessage(res.message || "Registered.");
    } catch (err) {
      setError(describeError(err));
    } finally {
      setBusy(false);
    }
  }

  if (shareCode || (message && token)) {
    return (
      <div className="auth-screen">
        <div className="auth-card">
          <p className="auth-brand">RippleOps</p>
          <h1>You&apos;re in</h1>
          <p className="auth-sub">{message}</p>
          {shareCode && (
            <div className="invite-share">
              <p>Give this code to teammates:</p>
              <code>{shareCode}</code>
            </div>
          )}
          <button type="button" onClick={() => nav("/app/ask")}>
            Open console
          </button>
        </div>
      </div>
    );
  }

  return (
    <div className="auth-screen">
      <form className="auth-card" onSubmit={onSubmit}>
        <p className="auth-brand">RippleOps</p>
        <h1>Create account</h1>
        <p className="auth-sub">Use an invite code from your admin</p>
        <label>
          Name
          <input required value={name} onChange={(e) => setName(e.target.value)} />
        </label>
        <label>
          Email
          <input type="email" required value={email} onChange={(e) => setEmail(e.target.value)} />
        </label>
        <label>
          Password
          <input
            type="password"
            required
            minLength={8}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </label>
        <label>
          Invite code
          <input
            required
            type="password"
            autoComplete="off"
            spellCheck={false}
            value={invite}
            onChange={(e) => setInvite(e.target.value)}
          />
        </label>
        {error && <p className="auth-error">{error}</p>}
        <button type="submit" disabled={busy}>
          {busy ? "Creating…" : "Register"}
        </button>
        <p className="auth-foot">
          Already registered? <Link to="/login">Sign in</Link>
        </p>
      </form>
    </div>
  );
}
