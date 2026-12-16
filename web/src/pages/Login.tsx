import { AnsibleMark, Motto } from "../components/Brand";
import { useEffect, useState } from "react";
import { Terminal } from "lucide-react";
import { api } from "../lib/api";
import { useAuth } from "../lib/auth";
import { usePrefs } from "../lib/prefs";
import { ErrorText, Field, Spinner } from "../components/ui";

export function Login() {
  const { t, skin } = usePrefs();
  const { needsSetup, refresh, pendingFactor, providers, oidcAutoLogin } = useAuth();
  // SSO auto-login: send unauthenticated users straight to the IdP. The ?local=1
  // escape hatch (or an sso_error) shows the form instead of looping.
  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    if (!pendingFactor && oidcAutoLogin && providers.oidc && !needsSetup && !params.has("local") && !params.has("sso_error")) {
      window.location.href = "/api/auth/oidc/login";
    }
  }, [oidcAutoLogin, providers.oidc, needsSetup, pendingFactor]);
  const [username, setUsername] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [recover, setRecover] = useState(false);
  const [remember, setRemember] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setBusy(true);
    try {
      if (pendingFactor) {
        await api.verifyLogin(code, remember);
        setRecover(false);
      } else if (needsSetup) {
        await api.setup({ username, email, password });
      } else {
        await api.login(username, password);
      }
      setPassword("");
      setCode("");
      setRemember(false);
      await refresh();
      setBusy(false);
    } catch (err) {
      setError((err as Error).message);
      setBusy(false);
    }
  };

  return (
    <div className={skin === "roethof" ? "fox-login" : "flex min-h-screen items-center justify-center bg-bg px-4"}>
      <div className={skin === "roethof" ? "fox-form" : "w-full max-w-sm"}>
        <div className="mb-6 flex flex-col items-center text-center">
          {skin === "roethof" ? <AnsibleMark size={48} /> : (
            <div className="mb-3 grid h-12 w-12 place-items-center rounded-xl bg-accent/15 text-accent">
              <Terminal size={24} />
            </div>
          )}
          <h1 className="text-xl font-semibold tracking-tight text-ink">ansible·ui</h1>
          <p className="mt-1 text-sm text-ink-dim">
            {needsSetup ? t("login.setupSub") : t("login.signinSub")}
          </p>
        </div>

        <form onSubmit={submit} className="card space-y-4 p-6">
          {!pendingFactor && <>
          <Field label={t("common.username")}>
            <input
              className="input"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              autoFocus
              autoComplete="username"
            />
          </Field>
          {needsSetup && (
            <Field label={t("common.email")} hint={t("common.optional")}>
              <input
                className="input"
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                autoComplete="email"
              />
            </Field>
          )}
          <Field label={t("common.password")}>
            <input
              className="input"
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete={needsSetup ? "new-password" : "current-password"}
            />
          </Field>
          </>}
          {pendingFactor && <>
            {pendingFactor.method === "setup" && <>
              <h2 className="font-semibold">Set up two-factor authentication</h2>
              <p className="text-sm text-ink-dim">{t("set.2faScan")}</p>
              {pendingFactor.qrDataUri && <img className="mx-auto rounded bg-white p-2" width={208} height={208} src={pendingFactor.qrDataUri} alt="Authenticator QR code" />}
              <details><summary className="cursor-pointer text-xs">{t("set.2faSecretManual")}</summary>
                <code className="block select-all break-all text-sm">{pendingFactor.secret}</code>
              </details>
            </>}
            {pendingFactor.method === "totp" && <button type="button" className="btn-ghost text-sm" onClick={() => { setRecover(!recover); setCode(""); setRemember(false); setError(""); }}>
              {recover ? "Use authenticator" : "Use a recovery code"}
            </button>}
            <Field label={recover ? "Recovery code" : t("login.twoFactorCode")} hint={recover ? "One use. You will need to set up a new authenticator." : pendingFactor.method === "email" ? t("login.emailOtpHint") : t("login.twoFactorHint")}>
              <input
                className="input text-center font-mono tracking-[0.4em]"
                value={code}
                onChange={(e) => setCode(recover ? e.target.value.trim().toLowerCase().slice(0, 32) : e.target.value.replace(/\D/g, "").slice(0, 6))}
                inputMode={recover ? "text" : "numeric"}
                autoComplete="one-time-code"
                placeholder={recover ? "Recovery code" : "000000"} type={recover ? "password" : "text"}
                autoFocus
              />
            </Field>
            {!recover && <label className="flex items-center gap-2 text-sm text-ink">
              <input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} />
              Trust this browser for {pendingFactor.trustDays ?? 30} days
            </label>}
            <p className="text-xs text-ink-dim">Use only on a private device. Your regular sign-in is still required.</p>
            <button type="button" className="btn-ghost" disabled={busy} onClick={async () => {
              try { await api.cancelLogin(); setRecover(false); setCode(""); setRemember(false); setError(""); await refresh(); }
              catch (e) { setError((e as Error).message); }
            }}>Back to sign in</button>
          </>}
          {error && <ErrorText>{error}</ErrorText>}
          <button className="btn-primary w-full" disabled={busy || (pendingFactor ? code.length !== (recover ? 32 : 6) : !username || !password)}>
            {busy ? <Spinner /> : null}
            {needsSetup ? t("login.createAccount") : pendingFactor ? t("login.verify") : t("login.signin")}
          </button>

          {!pendingFactor && !needsSetup && (providers.oidc || providers.saml || providers.github || providers.bitbucket) && (
            <>
              <div className="relative py-1 text-center">
                <span className="relative bg-panel px-2 text-xs text-ink-faint">{t("login.or")}</span>
                <span className="absolute inset-x-0 top-1/2 -z-10 h-px bg-border" />
              </div>
              {providers.oidc && (
                <a href="/api/auth/oidc/login" className="btn-outline w-full justify-center">
                  {t("login.sso")}
                </a>
              )}
              {providers.saml && (
                <a href="/api/auth/saml/login" className="btn-outline w-full justify-center">
                  {t("login.saml")}
                </a>
              )}
              {providers.github && (
                <a href="/api/auth/github/login" className="btn-outline w-full justify-center">
                  {t("login.github")}
                </a>
              )}
              {providers.bitbucket && (
                <a href="/api/auth/bitbucket/login" className="btn-outline w-full justify-center">
                  {t("login.bitbucket")}
                </a>
              )}
            </>
          )}
          {!pendingFactor && !needsSetup && providers.ldap && (
            <p className="text-center text-xs text-ink-faint">{t("login.ldapNote")}</p>
          )}
        </form>
        {skin === "roethof" && <Motto />}
      </div>
    </div>
  );
}
