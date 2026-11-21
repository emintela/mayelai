import { Link } from "react-router-dom";
import {
  ArrowDown,
  ArrowRight,
  ArrowUp,
  BookOpen,
  CalendarDays,
  ChevronRight,
  Globe2,
  RefreshCcw,
  ShieldCheck,
  Sprout,
  Tag,
  TrendingDown,
  Users,
  Wallet,
} from "lucide-react";
import { useLang, useT } from "@/lib/i18n";
import { cn } from "@/lib/utils";
import { card, money } from "../ui";
import { CategoryIcon, catColor, shown } from "./shared";

// ---------- month ----------

const rangeText = (lang) => {
  const now = new Date();
  const first = new Date(now.getFullYear(), now.getMonth(), 1);
  const last = new Date(now.getFullYear(), now.getMonth() + 1, 0);
  const f = (d) => d.toLocaleDateString(lang, { month: "short", day: "numeric" });
  return `${f(first)} – ${f(last)}`;
};

// The 5 biggest categories, the rest as "Other".
function slices(o) {
  const list = o.month.by_category.filter((c) => c.cents > 0);
  const top = list.slice(0, 5);
  const rest = list.slice(5).reduce((n, c) => n + c.cents, 0);
  if (rest > 0) top.push({ category: "OTHER", cents: rest, other: true });
  return top;
}

function budgetChip(spent, budget) {
  if (!(budget > 0)) return null;
  const p = Math.round((spent / budget) * 100);
  const tone = p > 100 ? "bg-[#fbe4ea] text-os-danger" : p >= 80 ? "bg-os-warn-soft text-os-warn" : "bg-os-money-soft text-os-money";
  return { p, tone };
}

export function Donut({ parts, total, size = 148, stroke = 20, children }) {
  const r = (size - stroke) / 2;
  const len = 2 * Math.PI * r;
  const gap = parts.length > 1 ? 3 : 0;
  let at = 0;
  return (
    <div className="relative shrink-0" style={{ width: size, height: size }}>
      <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} className="-rotate-90" aria-hidden="true">
        <circle cx={size / 2} cy={size / 2} r={r} fill="none" stroke="var(--os-line-soft, #efecf7)" strokeWidth={stroke} />
        {parts.map((p) => {
          const l = (p.cents / Math.max(total, 1)) * len;
          const seg = (
            <circle
              key={p.category}
              cx={size / 2}
              cy={size / 2}
              r={r}
              fill="none"
              stroke={p.other ? "#b9b3cc" : catColor(p.category)}
              strokeWidth={stroke}
              strokeDasharray={`${Math.max(l - gap, 0.01)} ${len}`}
              strokeDashoffset={-at}
            />
          );
          at += l;
          return seg;
        })}
      </svg>
      <div className="absolute inset-0 flex flex-col items-center justify-center text-center">{children}</div>
    </div>
  );
}

// Where the month's money went: a ring and the top categories.
function Breakdown({ o, hidden }) {
  const t = useT();
  const lang = useLang();
  const parts = slices(o);
  const total = o.month.spent_cents;
  if (!parts.length) return <p className="py-4 text-center text-[13px] text-os-muted">{t("mcNone")}</p>;
  return (
    <div className="flex flex-col items-center gap-4 min-[400px]:flex-row min-[400px]:items-center">
      <Donut parts={parts} total={total} size={140} stroke={18}>
        <span className="os-display text-[17px] font-extrabold leading-tight">{shown(hidden, money(total, o.currency, lang))}</span>
        <span className="text-[11.5px] text-os-muted">{t("mcSpending")}</span>
      </Donut>
      <ul className="w-full min-w-0 flex-1 divide-y divide-os-line">
        {parts.map((p) => {
          const row = (
            <>
              <CategoryIcon category={p.other ? "OTHER" : p.category} size={30} />
              <span className="min-w-0 flex-1 truncate text-[13.5px] font-semibold">{p.other ? t("mcOther") : t(`finCat_${p.category}`)}</span>
              <span className="os-display shrink-0 text-[13.5px] font-bold">{shown(hidden, money(p.cents, o.currency, lang))}</span>
              <span className="w-9 shrink-0 text-right text-[12px] text-os-muted">{Math.round((p.cents / Math.max(total, 1)) * 100)}%</span>
            </>
          );
          return (
            <li key={p.category}>
              {p.other ? (
                <span className="flex items-center gap-2.5 py-1.5">{row}</span>
              ) : (
                <Link to={`/onsave/fin?tab=transactions&category=${p.category}`} className="flex items-center gap-2.5 py-1.5">
                  {row}
                </Link>
              )}
            </li>
          );
        })}
      </ul>
    </div>
  );
}

function CardLinks({ budget }) {
  const t = useT();
  return (
    <div className="mt-3 flex items-center justify-between gap-2 border-t border-os-line pt-3 text-[13px] font-semibold text-os-brand">
      <Link to="/onsave/fin?tab=transactions" className="inline-flex items-center gap-1 hover:underline">
        {t("mcSeeTxns")} <ArrowRight className="h-3.5 w-3.5" />
      </Link>
      <Link to="/onsave/budget" className="inline-flex items-center gap-1 hover:underline">
        {budget > 0 ? t("mcBudget") : t("mcSetBudget")} <ArrowRight className="h-3.5 w-3.5" />
      </Link>
    </div>
  );
}

// Home: the month's spending, the budget and where it went.
export function MonthCard({ o, hidden, budgetCents = 0, className }) {
  const t = useT();
  const lang = useLang();
  const spent = o.month.spent_cents;
  const chip = budgetChip(spent, budgetCents);
  const width = budgetCents > 0 ? Math.min(100, (spent / budgetCents) * 100) : 0;
  return (
    <section className={cn(card, "p-4", className)}>
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-[15px] font-bold">{t("mcTitle")}</h2>
        <span className="flex items-center gap-1.5 text-[12px] text-os-muted">
          {rangeText(lang)} <CalendarDays className="h-4 w-4 text-os-brand" aria-hidden="true" />
        </span>
      </div>
      <div className="mt-1 flex items-end justify-between gap-2">
        <p className="flex min-w-0 flex-wrap items-baseline gap-x-1.5">
          <span className="os-display text-[30px] font-extrabold leading-tight">{shown(hidden, money(spent, o.currency, lang))}</span>
          {budgetCents > 0 && <span className="text-[14px] text-os-muted">{t("mcOf", { amount: shown(hidden, money(budgetCents, o.currency, lang)) })}</span>}
        </p>
        {chip && !hidden && <span className={cn("mb-1.5 shrink-0 rounded-full px-2.5 py-1 text-[13px] font-bold", chip.tone)}>{chip.p}%</span>}
      </div>
      {budgetCents > 0 && (
        <div className="mt-2 h-2.5 overflow-hidden rounded-full bg-os-line-soft">
          <div className={cn("h-full rounded-full", chip.p > 100 ? "bg-os-danger" : "bg-os-brand")} style={{ width: `${width}%` }} />
        </div>
      )}
      <div className="mt-4">
        <Breakdown o={o} hidden={hidden} />
      </div>
      <CardLinks budget={budgetCents} />
    </section>
  );
}

// Whole dollars, so three numbers fit side by side.
const whole = (c) => Math.round(c / 100) * 100;

// AI Fin: the month at the top, in the brand color, with three quick numbers.
export function FinHero({ o, hidden, budgetCents = 0 }) {
  const t = useT();
  const lang = useLang();
  const m = o.month;
  const chip = budgetChip(m.spent_cents, budgetCents);
  const vs = m.last_month_cents > 0 ? ((m.spent_cents - m.last_month_cents) / m.last_month_cents) * 100 : null;
  const left = budgetCents - m.spent_cents;
  const pills = [
    vs != null && {
      icon: vs > 0 ? ArrowUp : ArrowDown,
      tone: vs > 0 ? "text-os-warn" : "text-os-money",
      value: `${vs > 0 ? "+" : ""}${vs.toFixed(1)}%`,
      label: t("mcVsLast"),
    },
    {
      icon: CalendarDays,
      tone: left < 0 ? "text-os-danger" : "text-os-brand",
      value: budgetCents > 0 ? shown(hidden, money(whole(Math.abs(left)), o.currency, lang)) : "—",
      label: budgetCents > 0 ? (left < 0 ? t("mcOver") : t("mcLeft")) : t("mcNoBudget"),
      to: "/onsave/budget",
    },
    o.safe && {
      icon: ShieldCheck,
      tone: o.safe.safe_cents <= 0 ? "text-os-danger" : "text-os-money",
      value: shown(hidden, money(whole(o.safe.safe_cents), o.currency, lang)),
      label: t("mcSafe"),
    },
  ].filter(Boolean);
  return (
    <section className="relative overflow-hidden rounded-[28px] bg-gradient-to-br from-[#4a2fc9] via-[#5a3fd4] to-[#8a6cf0] p-4 text-white shadow-[0_14px_30px_rgba(90,63,212,0.3)]">
      <svg viewBox="0 0 400 120" preserveAspectRatio="none" aria-hidden="true" className="pointer-events-none absolute inset-x-0 top-14 h-24 w-full opacity-40">
        <path d="M0 100 C60 95 90 70 140 78 S220 60 260 52 S340 20 400 14" fill="none" stroke="white" strokeWidth="2.5" />
        <path d="M0 100 C60 95 90 70 140 78 S220 60 260 52 S340 20 400 14 L400 120 L0 120 Z" fill="white" fillOpacity="0.08" />
      </svg>
      <div className="relative flex items-start gap-3">
        <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-2xl bg-white/15">
          <Wallet className="h-6 w-6" aria-hidden="true" />
        </span>
        <div className="min-w-0 flex-1">
          <p className="text-[14px] font-semibold text-white/85">{t("mcTitle")}</p>
          <p className="flex flex-wrap items-baseline gap-x-1.5">
            <span className="os-display text-[30px] font-extrabold leading-tight">{shown(hidden, money(m.spent_cents, o.currency, lang))}</span>
            {budgetCents > 0 && <span className="text-[14px] text-white/80">{t("mcOf", { amount: shown(hidden, money(budgetCents, o.currency, lang)) })}</span>}
          </p>
        </div>
        {chip && !hidden && <span className="shrink-0 rounded-full bg-[#fdf0cf] px-2.5 py-1 text-[13px] font-bold text-[#8a5a00]">{chip.p}%</span>}
      </div>
      <div className={cn("relative mt-4 grid gap-2", pills.length === 3 ? "grid-cols-3" : "grid-cols-2")}>
        {pills.map((p) => {
          const Icon = p.icon;
          const body = (
            <>
              <Icon className={cn("h-4 w-4 shrink-0", p.tone)} aria-hidden="true" />
              <span className="min-w-0">
                <span className="os-display block truncate text-[14px] font-extrabold text-[#1d1636]">{p.value}</span>
                <span className="block text-[10.5px] leading-tight text-[#6b6580]">{p.label}</span>
              </span>
            </>
          );
          const cls = "flex min-w-0 items-center gap-1.5 rounded-2xl bg-white px-2 py-2";
          return p.to ? (
            <Link key={p.label} to={p.to} className={cls}>
              {body}
            </Link>
          ) : (
            <span key={p.label} className={cls}>
              {body}
            </span>
          );
        })}
      </div>
    </section>
  );
}

// AI Fin: where the month went, under the hero.
export function WhereItWent({ o, hidden, budgetCents = 0 }) {
  const t = useT();
  return (
    <section className={cn(card, "p-4")}>
      <h2 className="mb-3 text-[15px] font-bold">{t("finByCategory")}</h2>
      <Breakdown o={o} hidden={hidden} />
      <CardLinks budget={budgetCents} />
    </section>
  );
}

// ---------- tools ----------

export const DEBT_TOOL = { to: "/onsave/debt", icon: TrendingDown, color: "#d64545", title: "tlDebt", body: "tlDebtBody", short: "tlDebt2" };

export const TOOLS = [
  { to: "/onsave/deals", icon: Tag, color: "#7c4dff", title: "tlDeals", body: "tlDealsBody", short: "tlDeals2" },
  { to: "/onsave/subscriptions", icon: RefreshCcw, color: "#1f9d61", title: "tlSubs", body: "tlSubsBody", short: "tlSubs2" },
  { to: "/onsave/remit", icon: Globe2, color: "#2f7de1", title: "tlRemit", body: "tlRemitBody", short: "tlRemit2" },
  { to: "/onsave/invest", icon: Sprout, color: "#2e9d5b", title: "tlInvest", body: "tlInvestBody", short: "tlInvest2" },
  { to: "/onsave/save", icon: Users, color: "#e0852b", title: "tlFamily", body: "tlFamilyBody", short: "tlFamily2" },
  { to: "/onsave/learn", icon: BookOpen, color: "#5a3fd4", title: "tlLearn", body: "tlLearnBody", short: "tlLearn2" },
];

// The tools grid: debt payoff first, in place of the remittance optimizer
// (still in the tool chips and in AI Fin Tools pages).
const GRID = [DEBT_TOOL, ...TOOLS.filter((x) => x.to !== "/onsave/remit")];

export function ToolIcon({ tool, size = 44 }) {
  const Icon = tool.icon;
  return (
    <span className="flex shrink-0 items-center justify-center rounded-2xl" style={{ width: size, height: size, background: `${tool.color}1f`, color: tool.color }}>
      <Icon className="h-[48%] w-[48%]" aria-hidden="true" />
    </span>
  );
}

export function ToolsCard() {
  const t = useT();
  return (
    <section>
      <div className="mb-2.5 flex items-start gap-2">
        <span className="mt-0.5 text-os-brand" aria-hidden="true">
          ✦
        </span>
        <div>
          <h2 className="os-display text-[19px] font-extrabold leading-tight">{t("tlTitle")}</h2>
          <p className="text-[13px] text-os-muted">{t("tlBody")}</p>
        </div>
      </div>
      <div className="grid grid-cols-2 gap-2.5">
        {GRID.map((x) => (
          <Link key={x.to} to={x.to} className={cn(card, "flex flex-col gap-2 rounded-2xl p-3 transition hover:border-os-brand/40 active:scale-[0.98]")}>
            <ToolIcon tool={x} size={40} />
            <span className="text-[13.5px] font-bold leading-snug">{t(x.title)}</span>
            <span className="-mt-1 text-[12px] leading-snug text-os-muted">{t(x.body)}</span>
          </Link>
        ))}
      </div>
      <Link to="/onsave/alerts" className="mt-2.5 flex items-center gap-3 rounded-2xl border border-os-brand/15 bg-os-brand-soft p-3 transition active:scale-[0.99]">
        <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl bg-os-card text-os-brand">
          <ShieldCheck className="h-6 w-6" aria-hidden="true" />
        </span>
        <span className="min-w-0 flex-1">
          <span className="block text-[14.5px] font-bold">{t("tlGuard")}</span>
          <span className="block text-[12.5px] text-os-muted">{t("tlGuardBody")}</span>
        </span>
        <ChevronRight className="h-5 w-5 shrink-0 text-os-brand" aria-hidden="true" />
      </Link>
    </section>
  );
}
