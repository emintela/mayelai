import { useEffect, useRef, useState } from "react";
import { Loader2, MessageSquareText, X } from "lucide-react";
import { errorText, useApi } from "@/lib/api";
import { useLang, useT } from "@/lib/i18n";
import { cn } from "@/lib/utils";
import { ErrorNote, btnBrand, field, iconBtn, label, smallBtn } from "../ui";

// Confirm a phone number for text alerts: enter the number, then the
// 6-digit code texted to it. onDone(phone) runs once it's confirmed.
export default function PhoneSheet({ current, onClose, onDone }) {
  const t = useT();
  const lang = useLang();
  const api = useApi();
  const [step, setStep] = useState("phone");
  const [phone, setPhone] = useState("");
  const [pending, setPending] = useState("");
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(null);
  const [wait, setWait] = useState(0); // seconds before "send again"
  const codeRef = useRef(null);

  useEffect(() => {
    const onKey = (e) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);
  useEffect(() => {
    if (!wait) return;
    const id = setTimeout(() => setWait((w) => w - 1), 1000);
    return () => clearTimeout(id);
  }, [wait]);

  const run = async (fn) => {
    setBusy(true);
    setError(null);
    try {
      await fn();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  const send = (number) =>
    run(async () => {
      const out = await api.smsStart(number, lang);
      setPending(out.pending);
      setCode("");
      setStep("code");
      setWait(60);
      setTimeout(() => codeRef.current?.focus(), 50);
    });
  const verify = (value) =>
    run(async () => {
      const out = await api.smsVerify(value);
      await onDone(out.phone);
    });

  const submit = (e) => {
    e.preventDefault();
    if (step === "phone") send(phone);
    else verify(code);
  };

  return (
    <div className="fixed inset-0 z-40 flex flex-col justify-end bg-black/40" onClick={onClose}>
      <form
        role="dialog"
        aria-label={t("smsTitle")}
        onSubmit={submit}
        onClick={(e) => e.stopPropagation()}
        className="onsave mx-auto w-full max-w-lg space-y-4 rounded-t-[28px] bg-os-bg px-5 pt-3"
        style={{ paddingBottom: "max(env(safe-area-inset-bottom), 20px)" }}
      >
        <span className="mx-auto block h-1.5 w-10 rounded-full bg-os-line" />
        <div className="flex items-center gap-3">
          <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-os-brand-soft text-os-brand">
            <MessageSquareText className="h-5 w-5" aria-hidden="true" />
          </span>
          <h2 className="os-display flex-1 text-xl font-extrabold">{t("smsTitle")}</h2>
          <button type="button" onClick={onClose} aria-label={t("osClose")} className={iconBtn}>
            <X className="h-5 w-5" />
          </button>
        </div>

        {step === "phone" ? (
          <>
            <p className="text-[14px] leading-snug text-os-muted">{t(current ? "smsChangeBody" : "smsBody")}</p>
            <label className="block">
              <span className={label}>{t("smsNumber")}</span>
              <input
                value={phone}
                onChange={(e) => setPhone(e.target.value)}
                type="tel"
                inputMode="tel"
                autoComplete="tel"
                autoFocus
                placeholder="+1 555 123 4567"
                className={cn(field, "text-lg font-semibold")}
              />
            </label>
            <p className="text-[12px] leading-snug text-os-muted">{t("smsFine")}</p>
          </>
        ) : (
          <>
            <p className="text-[14px] leading-snug text-os-muted">{t("smsSent", { phone: pending })}</p>
            <label className="block">
              <span className={label}>{t("smsCode")}</span>
              <input
                ref={codeRef}
                value={code}
                onChange={(e) => {
                  const v = e.target.value.replace(/\D/g, "").slice(0, 6);
                  setCode(v);
                  if (v.length === 6 && !busy) verify(v);
                }}
                inputMode="numeric"
                autoComplete="one-time-code"
                placeholder="123456"
                className={cn(field, "os-display text-center text-2xl font-bold tracking-[0.4em]")}
              />
            </label>
            <div className="flex items-center justify-between">
              <button type="button" onClick={() => setStep("phone")} className={smallBtn}>
                {t("smsOther")}
              </button>
              <button type="button" disabled={busy || wait > 0} onClick={() => send(pending)} className={smallBtn}>
                {wait > 0 ? t("smsAgainIn", { n: wait }) : t("smsAgain")}
              </button>
            </div>
          </>
        )}
        <ErrorNote>{error}</ErrorNote>
        <button disabled={busy || (step === "phone" ? phone.trim().length < 7 : code.length !== 6)} className={cn(btnBrand, "w-full")}>
          {busy && <Loader2 className="h-4 w-4 animate-spin" />} {t(step === "phone" ? "smsSend" : "smsConfirm")}
        </button>
      </form>
    </div>
  );
}
