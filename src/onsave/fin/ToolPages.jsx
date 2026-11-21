import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { CheckCircle2, ChevronLeft, Clock, Lightbulb, Loader2, Sparkles } from "lucide-react";
import { errorText, useApi } from "@/lib/api";
import { useLang, useT } from "@/lib/i18n";
import { todayISO } from "@/lib/money";
import { cn } from "@/lib/utils";
import { ErrorNote, Spinner, card, iconBtn, money, smallBtn } from "../ui";
import { SentHomeCard, useSentHome } from "./insights";
import { ToolsNav } from "./FinNav";
import { TOOLS, ToolIcon } from "./MonthCard";
import { CategoryIcon } from "./shared";

// ---------- shared ----------

// Opens Mayele with a question ready. fin: answer with the person's finances.
export const askLink = (q, fin = false) => `/onsave/ask?fin=${fin ? 1 : 0}&q=${encodeURIComponent(q)}`;

export function ToolHeader({ tool, title, body }) {
  const t = useT();
  const x = TOOLS.find((y) => y.to === tool);
  return (
    <>
      <ToolsNav />
      <header className="flex items-start gap-3">
        <Link to="/onsave/fin" aria-label={t("back")} className={cn(iconBtn, "shrink-0")}>
          <ChevronLeft className="h-5 w-5" />
        </Link>
        {x && <ToolIcon tool={x} size={44} />}
        <div className="min-w-0 flex-1">
          <h1 className="os-display text-[22px] font-extrabold leading-tight">{title}</h1>
          {body && <p className="text-[13px] text-os-muted">{body}</p>}
        </div>
      </header>
    </>
  );
}

export function AskButton({ to, children, dark = true }) {
  return (
    <Link
      to={to}
      className={cn(
        "flex min-h-12 items-center justify-center gap-2 rounded-full px-4 text-center text-[15px] font-semibold",
        dark ? "bg-os-deep text-white" : "border border-os-brand/25 bg-os-brand-soft text-os-brand-ink"
      )}
    >
      <Sparkles className={cn("h-4 w-4 shrink-0", dark && "text-os-mint")} /> {children}
    </Link>
  );
}

const HOME_KEY = "mayelai.homeCountry";

// The country "back home", remembered on this device (DR Congo by default).
export function useHomeCountry() {
  const api = useApi();
  const [list, setList] = useState([]);
  const [code, setCode] = useState(() => {
    try {
      return localStorage.getItem(HOME_KEY) || "COD";
    } catch {
      return "COD";
    }
  });
  useEffect(() => {
    api
      .worldCountries()
      .then((d) => setList(d.countries))
      .catch(() => {});
  }, [api]);
  const set = (c) => {
    setCode(c);
    try {
      localStorage.setItem(HOME_KEY, c);
    } catch {
      /* private mode */
    }
  };
  return [code, set, list];
}

const flag = (iso2) => (iso2 ? String.fromCodePoint(...[...iso2.toUpperCase()].map((c) => 0x1f1a5 + c.charCodeAt(0))) : "");
export const countryName = (c, lang) => (c ? (lang === "fr" ? c.name_fr : c.name) : "");

export function CountrySelect({ code, setCode, list }) {
  const t = useT();
  const lang = useLang();
  if (!list.length) return null;
  return (
    <label className={cn(card, "flex items-center gap-3 px-4 py-2.5")}>
      <span className="text-[13px] font-semibold text-os-muted">{t("invCountry")}</span>
      <select value={code} onChange={(e) => setCode(e.target.value)} className="min-w-0 flex-1 bg-transparent text-right text-[15px] font-semibold outline-none">
        {list.map((c) => (
          <option key={c.code} value={c.code}>
            {flag(c.iso2)} {countryName(c, lang)}
          </option>
        ))}
      </select>
    </label>
  );
}

export function useCountry(code) {
  const api = useApi();
  const [state, setState] = useState({ code: null, data: null, error: null });
  useEffect(() => {
    let live = true;
    api
      .worldCountry(code)
      .then((d) => live && setState({ code, data: d, error: null }))
      .catch((e) => live && setState({ code, data: null, error: errorText(e) }));
    return () => {
      live = false;
    };
  }, [api, code]);
  const loading = state.code !== code;
  return { data: loading ? null : state.data, error: loading ? null : state.error, loading };
}

const fmtNum = (n, lang, digits = 1) => n.toLocaleString(lang, { maximumFractionDigits: digits });

// ---------- deals ----------

const DEAL_TABS = [
  ["all", "dlAll", null],
  ["groceries", "dlGroceries", ["FOOD_AND_DRINK"]],
  ["shopping", "dlShopping", ["GENERAL_MERCHANDISE", "PERSONAL_CARE", "HOME_IMPROVEMENT"]],
  ["travel", "dlTravel", ["TRAVEL", "TRANSPORTATION"]],
];
const SHOP_CATS = ["FOOD_AND_DRINK", "GENERAL_MERCHANDISE", "PERSONAL_CARE", "HOME_IMPROVEMENT", "TRAVEL", "TRANSPORTATION"];

export function DealsPage() {
  const t = useT();
  const lang = useLang();
  const api = useApi();
  const [tab, setTab] = useState("all");
  const [rows, setRows] = useState(null);
  useEffect(() => {
    api
      .finTransactions({ limit: 250 })
      .then((d) => setRows(d.transactions))
      .catch(() => setRows([]));
  }, [api]);

  const month = todayISO().slice(0, 7);
  const cats = DEAL_TABS.find((x) => x[0] === tab)[2] || SHOP_CATS;
  const stores = useMemo(() => {
    const by = new Map();
    for (const x of rows || []) {
      if (x.amount_cents <= 0 || !x.date.startsWith(month) || !cats.includes(x.category)) continue;
      const name = x.merchant || x.name;
      const s = by.get(name) || { name, cents: 0, n: 0, category: x.category, logo: x.logo_url, currency: x.currency };
      s.cents += x.amount_cents;
      s.n += 1;
      by.set(name, s);
    }
    return [...by.values()].sort((a, b) => b.cents - a.cents).slice(0, 6);
  }, [rows, month, cats]);
  const tips = tab === "all" ? ["groceries1", "shopping1", "travel1"] : [1, 2, 3].map((i) => `${tab}${i}`);

  return (
    <div className="space-y-4 pt-2">
      <ToolHeader tool="/onsave/deals" title={t("dlTitle")} body={t("dlBody")} />
      <div className="-mx-5 flex gap-2 overflow-x-auto px-5 pb-1">
        {DEAL_TABS.map(([k, label]) => (
          <button
            key={k}
            type="button"
            onClick={() => setTab(k)}
            className={cn(smallBtn, "shrink-0", tab === k && "border-os-brand bg-os-btn text-white hover:bg-os-btn")}
          >
            {t(label)}
          </button>
        ))}
      </div>

      <section className="relative overflow-hidden rounded-3xl border border-dashed border-os-brand/40 bg-os-brand-soft p-4">
        <p className="flex items-center gap-2 text-[15px] font-bold text-os-brand-ink">
          <Clock className="h-4 w-4" aria-hidden="true" /> {t("dlSoonTitle")}
        </p>
        <p className="mt-1 text-[13px] leading-relaxed text-os-muted">{t("dlSoonBody")}</p>
      </section>

      <section className={cn(card, "p-4")}>
        <h2 className="text-[15px] font-bold">{t("dlStores")}</h2>
        {!rows ? (
          <div className="flex justify-center py-5">
            <Loader2 className="h-5 w-5 animate-spin text-os-muted" />
          </div>
        ) : !rows.length ? (
          <p className="pt-2 text-[13px] text-os-muted">
            {t("toolNeedBank")}{" "}
            <Link to="/onsave/fin" className="font-semibold text-os-brand">
              {t("toolGoFin")}
            </Link>
          </p>
        ) : stores.length ? (
          <ul className="mt-1 divide-y divide-os-line">
            {stores.map((s) => (
              <li key={s.name} className="flex items-center gap-3 py-2.5">
                <CategoryIcon category={s.category} logo={s.logo} size={38} />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-[14.5px] font-semibold">{s.name}</span>
                  <span className="block text-[12px] text-os-muted">{s.n === 1 ? t("dlTimes1") : t("dlTimes", { n: s.n })}</span>
                </span>
                <span className="os-display shrink-0 text-[14.5px] font-bold">{money(s.cents, s.currency, lang)}</span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="pt-2 text-[13px] text-os-muted">{t("dlStoresNone")}</p>
        )}
      </section>

      <section className={cn(card, "p-4")}>
        <h2 className="text-[15px] font-bold">{t("dlTips")}</h2>
        <ul className="mt-2 space-y-2.5">
          {tips.map((k) => (
            <li key={k} className="flex items-start gap-3">
              <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-os-money-soft text-os-money">
                <Lightbulb className="h-4 w-4" aria-hidden="true" />
              </span>
              <span className="text-[13.5px] leading-snug">{t(`dlTip_${k}`)}</span>
            </li>
          ))}
        </ul>
      </section>

      <AskButton to={askLink(t("dlAsk"), true)}>{t("toolAsk")}</AskButton>
    </div>
  );
}

// ---------- subscriptions ----------

export function SubscriptionsPage() {
  const t = useT();
  const lang = useLang();
  const api = useApi();
  const [v, setV] = useState(null);
  const [error, setError] = useState(null);
  useEffect(() => {
    api
      .finSubscriptions(todayISO())
      .then(setV)
      .catch((e) => setError(errorText(e)));
  }, [api]);
  const day = (iso) => new Date(iso + "T12:00:00Z").toLocaleDateString(lang, { month: "short", day: "numeric", timeZone: "UTC" });

  return (
    <div className="space-y-4 pt-2">
      <ToolHeader tool="/onsave/subscriptions" title={t("subTitle")} body={t("subBody")} />
      <ErrorNote>{error}</ErrorNote>
      {!v && !error && <Spinner />}
      {v && (
        <>
          {v.items.length > 0 && (
            <section className="rounded-3xl bg-os-deep p-5 text-white">
              <p className="os-display text-[30px] font-extrabold leading-tight">{t("subMonthly", { amount: money(v.monthly_cents, v.currency, lang) })}</p>
              <p className="mt-1 text-[14px] text-os-deep-muted">{t("subYearly", { amount: money(v.yearly_cents, v.currency, lang) })}</p>
            </section>
          )}
          <section className={cn(card, "px-4 py-1")}>
            {v.items.length ? (
              <ul className="divide-y divide-os-line">
                {v.items.map((x) => (
                  <li key={x.name} className="flex items-center gap-3 py-3">
                    <CategoryIcon category={x.category} size={40} />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-[15px] font-semibold">{x.name}</span>
                      <span className="block truncate text-[12px] text-os-muted">
                        {t(`finCat_${x.category}`)} · {t("subLast", { date: day(x.last_date) })}
                      </span>
                    </span>
                    <span className="shrink-0 text-right">
                      <span className="os-display block text-[15px] font-bold">{money(x.monthly_cents, v.currency, lang)}</span>
                      <span className="block text-[11px] text-os-muted">{t("subPerYear", { amount: money(x.monthly_cents * 12, v.currency, lang) })}</span>
                    </span>
                  </li>
                ))}
              </ul>
            ) : (
              <p className="py-4 text-[13px] text-os-muted">{t("subNone")}</p>
            )}
          </section>
          {v.items.length > 0 && <p className="px-1 text-[13px] leading-relaxed text-os-muted">{t("subHow")}</p>}
          <AskButton to={askLink(t("subAsk"), true)}>{t("subAskBtn")}</AskButton>
        </>
      )}
    </div>
  );
}

// ---------- sending money home ----------

export function RemitPage() {
  const t = useT();
  const lang = useLang();
  const [code, setCode, list] = useHomeCountry();
  const { data, loading } = useCountry(code);
  const sent = useSentHome();
  const meta = list.find((c) => c.code === code);
  const name = countryName(meta, lang) || code;

  return (
    <div className="space-y-4 pt-2">
      <ToolHeader tool="/onsave/remit" title={t("remTitle")} body={t("remBody")} />
      <CountrySelect code={code} setCode={setCode} list={list} />

      <section className="rounded-3xl bg-gradient-to-br from-[#1f5fbf] to-[#2f7de1] p-5 text-white">
        <p className="text-[13px] font-semibold text-white/80">{t("remRate")}</p>
        {loading ? (
          <Loader2 className="mt-2 h-6 w-6 animate-spin" />
        ) : data?.usd_rate ? (
          <>
            <p className="os-display mt-1 text-[28px] font-extrabold leading-tight">
              {t("remRateLine", { rate: fmtNum(data.usd_rate, lang, data.usd_rate > 100 ? 0 : 2), cur: data.currency })}
            </p>
            <p className="mt-2 text-[12.5px] leading-relaxed text-white/80">{t("remRateNote", { date: data.rate_date })}</p>
          </>
        ) : (
          <p className="mt-1 text-[14px]">{t("remRateNone")}</p>
        )}
      </section>

      <section className={cn(card, "p-4")}>
        <h2 className="text-[15px] font-bold">{t("remCheck")}</h2>
        <ul className="mt-2 space-y-2.5">
          {[1, 2, 3, 4, 5].map((i) => (
            <li key={i} className="flex items-start gap-2.5 text-[13.5px] leading-snug">
              <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-os-money" aria-hidden="true" />
              {t(`remCheck${i}`)}
            </li>
          ))}
        </ul>
      </section>

      <SentHomeCard data={sent} />
      <AskButton to={askLink(t("remAsk", { country: name }))}>{t("remAskBtn")}</AskButton>
    </div>
  );
}
