import { useEffect, useState } from "react";
import { HandHeart, ShieldCheck } from "lucide-react";
import { useApi } from "@/lib/api";
import { useLang, useT } from "@/lib/i18n";
import { todayISO } from "@/lib/money";
import { cn } from "@/lib/utils";
import { card, money } from "../ui";
import { shown } from "./shared";

const day = (iso, lang) => new Date(iso + "T12:00:00Z").toLocaleDateString(lang, { month: "short", day: "numeric", timeZone: "UTC" });
const monthName = (ym, lang) => new Date(ym + "-15T12:00:00Z").toLocaleDateString(lang, { month: "narrow", timeZone: "UTC" });

// "Safe to spend": bank cash minus bills still due this month, minus what
// the budgets keep for the rest of the month.
export function SafeCard({ o, hidden, className }) {
  const t = useT();
  const lang = useLang();
  const s = o?.safe;
  if (!s) return null;
  const cur = o.currency;
  const low = s.safe_cents <= 0;
  const m = (c) => shown(hidden, money(c, cur, lang));
  return (
    <section className={cn(card, "p-4", className)}>
      <p className="flex items-center gap-2 text-[14px] font-bold">
        <ShieldCheck className={cn("h-4 w-4", low ? "text-os-danger" : "text-os-money")} aria-hidden="true" /> {t("safeTitle")}
      </p>
      <p className={cn("os-display mt-0.5 text-[30px] font-extrabold leading-tight", low ? "text-os-danger" : "text-os-money")}>{m(s.safe_cents)}</p>
      <p className="text-[13px] text-os-muted">
        {low ? t("safeLow") : t("safeUntil", { date: day(s.until, lang), amount: m(s.per_day_cents) })}
      </p>
      <dl className="mt-3 space-y-1 rounded-2xl bg-os-line-soft px-3 py-2.5 text-[13px]">
        <div className="flex justify-between">
          <dt className="text-os-muted">{t("safeCash")}</dt>
          <dd className="font-semibold">{m(s.cash_cents)}</dd>
        </div>
        <div className="flex justify-between">
          <dt className="text-os-muted">
            {t("safeBills")}
            {s.bills.length > 0 && <span className="block text-[11.5px]">{s.bills.map((b) => b.name).slice(0, 3).join(", ")}</span>}
          </dt>
          <dd className="font-semibold">−{m(s.bills_cents)}</dd>
        </div>
        <div className="flex justify-between">
          <dt className="text-os-muted">{t("safeBudgets")}</dt>
          <dd className="font-semibold">−{m(s.budgets_cents)}</dd>
        </div>
      </dl>
    </section>
  );
}

export function useSentHome(enabled = true) {
  const api = useApi();
  const [data, setData] = useState(null);
  useEffect(() => {
    if (!enabled) return;
    api.finSentHome(todayISO()).then(setData).catch(() => {});
  }, [api, enabled]);
  return data;
}

// Money sent to family through transfer services, over 6 months.
export function SentHomeCard({ data, hidden, className }) {
  const t = useT();
  const lang = useLang();
  if (!data || !data.six_months_cents) return null;
  const cur = data.currency;
  const m = (c) => shown(hidden, money(c, cur, lang));
  const top = Math.max(...data.months.map((x) => x.cents), 1);
  return (
    <section className={cn(card, "p-4", className)}>
      <p className="flex items-center gap-2 text-[14px] font-bold">
        <HandHeart className="h-4 w-4 text-os-brand" aria-hidden="true" /> {t("sentTitle")}
      </p>
      <div className="mt-1 flex items-end justify-between gap-3">
        <span>
          <span className="os-display block text-[26px] font-extrabold leading-tight">{m(data.month_cents)}</span>
          <span className="block text-[12.5px] text-os-muted">{t("sentThisMonth", { amount: m(data.last_month_cents) })}</span>
        </span>
        <span className="flex h-14 items-end gap-1.5" aria-hidden="true">
          {data.months.map((x, i) => (
            <span key={x.month} className="flex flex-col items-center gap-0.5">
              <span
                className={cn("w-4 rounded-t-md", i === data.months.length - 1 ? "bg-os-brand" : "bg-os-brand/30")}
                style={{ height: `${Math.max(3, (x.cents / top) * 40)}px` }}
              />
              <span className="text-[9.5px] text-os-muted">{monthName(x.month, lang)}</span>
            </span>
          ))}
        </span>
      </div>
      <ul className="mt-3 divide-y divide-os-line border-t border-os-line">
        {data.by_service.slice(0, 4).map((x) => (
          <li key={x.category} className="flex justify-between py-2 text-[14px]">
            <span>{x.category}</span>
            <span className="font-semibold">{m(x.cents)}</span>
          </li>
        ))}
      </ul>
      <p className="text-[12px] text-os-muted">{t("sentSix", { amount: m(data.six_months_cents) })}</p>
    </section>
  );
}
