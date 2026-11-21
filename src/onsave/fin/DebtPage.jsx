import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { AlertTriangle, ChevronLeft, ChevronRight, CreditCard, Landmark, Loader2, MessageCircle, TrendingDown, X } from "lucide-react";
import { errorText, useApi } from "@/lib/api";
import { useLang, useT } from "@/lib/i18n";
import { centsToInput, todayISO } from "@/lib/money";
import { openPlaidLink } from "@/lib/plaid";
import { cn } from "@/lib/utils";
import { ToolsNav } from "./FinNav";
import { ErrorNote, Spinner, btnBrand, card, field, iconBtn, label, money, smallBtn } from "../ui";

// Debt payoff planner: cards and loans, and how fast they're gone paying a
// little more each month, highest rate first or smallest balance first.

const EXTRAS = [0, 5000, 10000, 25000, 50000];
const toCents = (s) => {
  const n = Number(String(s).replace(/\s/g, "").replace(",", "."));
  return Number.isFinite(n) && n > 0 ? Math.round(n * 100) : null;
};

function monthsFromNow(n, lang) {
  const d = new Date();
  d.setDate(1);
  d.setMonth(d.getMonth() + n);
  return d.toLocaleDateString(lang, { month: "long", year: "numeric" });
}
const shortDate = (iso, lang) => new Date(iso + "T12:00:00Z").toLocaleDateString(lang, { month: "short", day: "numeric", timeZone: "UTC" });

function BankDetails({ v, onDone }) {
  const t = useT();
  const lang = useLang();
  const api = useApi();
  const [busy, setBusy] = useState(null);
  const [error, setError] = useState(null);
  const fresh = v.banks.some((b) => b.liabilities === "");
  const consent = v.banks.filter((b) => b.liabilities === "consent");
  if (!v.available || (!fresh && !consent.length)) return null;

  const run = async (key, fn) => {
    setBusy(key);
    setError(null);
    try {
      await fn();
      onDone();
    } catch (e) {
      setError(e?.response ? errorText(e) : e?.message || errorText(e));
    } finally {
      setBusy(null);
    }
  };
  const allow = (b) =>
    run(b.id, async () => {
      const { link_token } = await api.finLinkToken(b.id, lang, true);
      if (await openPlaidLink(link_token)) await api.finDebtsEnable();
    });

  return (
    <section className={cn(card, "space-y-3 p-4")}>
      <p className="flex items-center gap-2 text-[14px] font-bold">
        <Landmark className="h-4 w-4 text-os-brand" aria-hidden="true" /> {t("debBankTitle")}
      </p>
      <p className="text-[13px] leading-snug text-os-muted">{t("debBankBody")}</p>
      {fresh && (
        <button type="button" disabled={!!busy} onClick={() => run("all", () => api.finDebtsEnable())} className={cn(btnBrand, "min-h-11 w-full")}>
          {busy === "all" && <Loader2 className="h-4 w-4 animate-spin" />} {t("debTurnOn")}
        </button>
      )}
      {consent.map((b) => (
        <button key={b.id} type="button" disabled={!!busy} onClick={() => allow(b)} className={cn(btnBrand, "min-h-11 w-full")}>
          {busy === b.id && <Loader2 className="h-4 w-4 animate-spin" />} {t("debConsent", { bank: b.name })}
        </button>
      ))}
      <ErrorNote>{error}</ErrorNote>
    </section>
  );
}

function DebtRow({ d, cur, paidOff, onEdit }) {
  const t = useT();
  const lang = useLang();
  return (
    <button type="button" onClick={() => onEdit(d)} className="flex w-full items-center gap-3 py-3 text-left">
      <span className="flex h-[38px] w-[38px] shrink-0 items-center justify-center rounded-full bg-os-brand-soft text-os-brand">
        {d.type === "credit" ? <CreditCard className="h-[18px] w-[18px]" aria-hidden="true" /> : <Landmark className="h-[18px] w-[18px]" aria-hidden="true" />}
      </span>
      <span className="min-w-0 flex-1">
        <span className="block truncate text-[15px] font-semibold">{d.name}</span>
        <span className="block truncate text-[12px] text-os-muted">
          {d.bank}
          {d.mask ? ` •••• ${d.mask}` : ""}
        </span>
        <span className="mt-1 flex flex-wrap gap-1.5 text-[11.5px] font-semibold">
          <span className={cn("rounded-full px-2 py-0.5", d.apr_source === "estimate" ? "bg-os-warn-soft text-os-warn" : "bg-os-line-soft")}>
            {d.apr.toFixed(2).replace(/\.?0+$/, "")}% APR{d.apr_source === "estimate" ? ` · ${t("debEst")}` : ""}
          </span>
          <span className={cn("rounded-full px-2 py-0.5", d.min_source === "estimate" ? "bg-os-warn-soft text-os-warn" : "bg-os-line-soft")}>
            {t("debMin", { amount: money(d.min_cents, cur, lang) })}
          </span>
          {d.overdue ? (
            <span className="rounded-full bg-[#fbe4ea] px-2 py-0.5 text-os-danger">{t("debOverdue")}</span>
          ) : (
            d.due_date && <span className="rounded-full bg-os-line-soft px-2 py-0.5">{t("debDue", { date: shortDate(d.due_date, lang) })}</span>
          )}
        </span>
      </span>
      <span className="shrink-0 text-right">
        <span className="block text-[15px] font-bold">{money(d.balance_cents, cur, lang)}</span>
        {paidOff > 0 && <span className="block text-[11.5px] text-os-money">{t("debPaidOff", { date: monthsFromNow(paidOff, lang) })}</span>}
      </span>
      <ChevronRight className="h-4 w-4 shrink-0 text-os-muted" aria-hidden="true" />
    </button>
  );
}

function DebtSheet({ d, cur, onClose, onSaved }) {
  const t = useT();
  const api = useApi();
  const [apr, setApr] = useState(d.apr_source === "estimate" ? "" : String(d.apr));
  const [min, setMin] = useState(d.min_source === "estimate" ? "" : centsToInput(d.min_cents));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(null);
  useEffect(() => {
    const onKey = (e) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);
  const save = async (aprValue, minValue) => {
    setBusy(true);
    setError(null);
    try {
      await api.finSetDebt(d.account_id, aprValue, minValue);
      onSaved();
    } catch (e) {
      setError(errorText(e));
      setBusy(false);
    }
  };
  const submit = (e) => {
    e.preventDefault();
    const a = apr.trim() === "" ? null : Number(apr.replace(",", "."));
    const m = min.trim() === "" ? null : toCents(min);
    if ((a !== null && !Number.isFinite(a)) || (min.trim() !== "" && !m)) return setError(t("debCheck"));
    save(a, m);
  };
  return (
    <div className="fixed inset-0 z-40 flex flex-col justify-end bg-black/40" onClick={onClose}>
      <form
        role="dialog"
        aria-label={d.name}
        onSubmit={submit}
        onClick={(e) => e.stopPropagation()}
        className="onsave mx-auto w-full max-w-lg space-y-4 rounded-t-[28px] bg-os-bg px-5 pt-3"
        style={{ paddingBottom: "max(env(safe-area-inset-bottom), 20px)" }}
      >
        <span className="mx-auto block h-1.5 w-10 rounded-full bg-os-line" />
        <div className="flex items-center justify-between gap-3">
          <h2 className="os-display truncate text-xl font-extrabold">{d.name}</h2>
          <button type="button" onClick={onClose} aria-label={t("osClose")} className={iconBtn}>
            <X className="h-5 w-5" />
          </button>
        </div>
        <p className="text-[13px] leading-snug text-os-muted">{t("debEditBody")}</p>
        <label className="block">
          <span className={label}>{t("debRate")}</span>
          <input value={apr} onChange={(e) => setApr(e.target.value)} inputMode="decimal" placeholder={String(d.apr)} className={field} />
        </label>
        <label className="block">
          <span className={label}>
            {t("debMinPay")} ({cur})
          </span>
          <input value={min} onChange={(e) => setMin(e.target.value)} inputMode="decimal" placeholder={centsToInput(d.min_cents)} className={field} />
        </label>
        <ErrorNote>{error}</ErrorNote>
        <button disabled={busy} className={cn(btnBrand, "w-full")}>
          {busy && <Loader2 className="h-4 w-4 animate-spin" />} {t("debSave")}
        </button>
        {(d.apr_source === "you" || d.min_source === "you") && (
          <button type="button" disabled={busy} onClick={() => save(null, null)} className={cn(smallBtn, "mx-auto flex")}>
            {t("debReset")}
          </button>
        )}
      </form>
    </div>
  );
}

export default function DebtPage() {
  const t = useT();
  const lang = useLang();
  const api = useApi();
  const [extra, setExtra] = useState(10000);
  const [strategy, setStrategy] = useState("avalanche");
  const [v, setV] = useState(null);
  const [error, setError] = useState(null);
  const [edit, setEdit] = useState(null);

  const load = useCallback(() => {
    api
      .finDebts(extra, todayISO())
      .then((d) => {
        setV(d);
        setError(null);
      })
      .catch((e) => setError(errorText(e)));
  }, [api, extra]);
  useEffect(load, [load]);

  const cur = v?.currency || "USD";
  const plan = v?.plans?.[strategy];
  const base = v?.plans?.minimum;
  const order = plan ? [...v.debts].sort((a, b) => monthOf(plan, a) - monthOf(plan, b)) : [];
  const saved = plan && base && !plan.never ? (base.never ? null : base.interest_cents - plan.interest_cents) : null;
  const sooner = plan && base && !plan.never && !base.never ? base.months - plan.months : 0;
  const estimates = v?.debts.some((d) => d.apr_source === "estimate" || d.min_source === "estimate");

  return (
    <div className="space-y-4 pt-2">
      <ToolsNav />
      <header className="flex items-center gap-3">
        <Link to="/onsave/fin" aria-label={t("back")} className={iconBtn}>
          <ChevronLeft className="h-5 w-5" />
        </Link>
        <span className="flex h-10 w-10 items-center justify-center rounded-full bg-os-brand-soft text-os-brand">
          <TrendingDown className="h-5 w-5" aria-hidden="true" />
        </span>
        <h1 className="os-display flex-1 text-2xl font-extrabold">{t("debTitle")}</h1>
      </header>
      <ErrorNote>{error}</ErrorNote>
      {!v && !error && <Spinner />}
      {v && !v.debts.length && (
        <p className={cn(card, "p-5 text-center text-[14px] text-os-muted")}>{v.banks.length ? t("debNone") : t("debNoBank")}</p>
      )}
      {v && v.debts.length > 0 && (
        <>
          <section className="rounded-3xl bg-os-deep p-5 text-white">
            <p className="text-[13px] opacity-80">{t("debOwed", { total: money(v.total_cents, cur, lang), min: money(v.min_total_cents, cur, lang) })}</p>
            {plan.never ? (
              <p className="mt-1 flex items-start gap-2 text-[17px] font-bold leading-snug">
                <AlertTriangle className="mt-0.5 h-5 w-5 shrink-0 text-[#ffb4c6]" aria-hidden="true" /> {t("debNever")}
              </p>
            ) : (
              <>
                <p className="os-display mt-1 text-[26px] font-extrabold leading-tight">{t("debFree", { date: monthsFromNow(plan.months, lang) })}</p>
                <p className="mt-0.5 text-[13px] opacity-80">
                  {t("debInterest", { amount: money(plan.interest_cents, cur, lang), n: plan.months })}
                </p>
              </>
            )}
            {saved > 0 && (
              <p className="mt-3 rounded-2xl bg-white/10 px-3 py-2 text-[13px] font-semibold text-os-mint">
                {sooner > 0 ? t("debSaves", { amount: money(saved, cur, lang), n: sooner }) : t("debSavesInterest", { amount: money(saved, cur, lang) })}
              </p>
            )}
            {base?.never && !plan.never && <p className="mt-3 rounded-2xl bg-white/10 px-3 py-2 text-[13px] font-semibold text-os-mint">{t("debMinNever")}</p>}
          </section>

          <section className={cn(card, "space-y-3 p-4")}>
            <p className="text-[14px] font-bold">{t("debExtra")}</p>
            <div className="flex flex-wrap gap-2">
              {EXTRAS.map((c) => (
                <button
                  key={c}
                  type="button"
                  onClick={() => setExtra(c)}
                  className={cn("h-9 rounded-full border px-3.5 text-[13px] font-semibold transition", extra === c ? "border-os-btn bg-os-btn text-white" : "border-os-line bg-os-bg")}
                >
                  +{money(c, cur, lang).replace(/[.,]00(?=\D*$)/, "")}
                </button>
              ))}
            </div>
            <div role="tablist" className="grid grid-cols-2 gap-2">
              {["avalanche", "snowball"].map((k) => (
                <button
                  key={k}
                  type="button"
                  role="tab"
                  aria-selected={strategy === k}
                  onClick={() => setStrategy(k)}
                  className={cn("rounded-2xl border p-3 text-left transition", strategy === k ? "border-os-btn bg-os-brand-soft" : "border-os-line")}
                >
                  <span className="block text-[14px] font-bold">{t(k === "avalanche" ? "debAvalanche" : "debSnowball")}</span>
                  <span className="block text-[12px] leading-snug text-os-muted">{t(k === "avalanche" ? "debAvalancheBody" : "debSnowballBody")}</span>
                </button>
              ))}
            </div>
          </section>

          <BankDetails v={v} onDone={load} />

          <section className={cn(card, "px-4 py-1")}>
            <h2 className="pt-3 text-[15px] font-bold">{t("debYour")}</h2>
            <div className="divide-y divide-os-line">
              {order.map((d) => (
                <DebtRow key={d.account_id} d={d} cur={cur} paidOff={monthOf(plan, d)} onEdit={setEdit} />
              ))}
            </div>
            {estimates && <p className="pb-3 text-[12px] leading-snug text-os-muted">{t("debEstNote")}</p>}
          </section>

          <Link to="/onsave/ask?fin=1" className={cn(card, "flex items-center gap-3 px-4 py-3 transition hover:border-os-brand/40")}>
            <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-os-brand-soft text-os-brand">
              <MessageCircle className="h-5 w-5" aria-hidden="true" />
            </span>
            <span className="flex-1 text-[15px] font-semibold">{t("debAsk")}</span>
            <ChevronRight className="h-5 w-5 text-os-muted" aria-hidden="true" />
          </Link>
        </>
      )}
      {edit && (
        <DebtSheet
          d={edit}
          cur={cur}
          onClose={() => setEdit(null)}
          onSaved={() => {
            setEdit(null);
            load();
          }}
        />
      )}
    </div>
  );
}

function monthOf(plan, d) {
  return plan?.order.find((s) => s.account_id === d.account_id)?.month || 0;
}
