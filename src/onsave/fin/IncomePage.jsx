import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import {
  Baby,
  BadgeCheck,
  Bike,
  BookOpen,
  Briefcase,
  ChefHat,
  ChevronRight,
  GraduationCap,
  Home,
  Laptop,
  Languages,
  Loader2,
  MessagesSquare,
  Package,
  Scissors,
  ShoppingBag,
  Store,
  Target,
  TrendingUp,
} from "lucide-react";
import { useApi } from "@/lib/api";
import { useLang, useT } from "@/lib/i18n";
import { todayISO } from "@/lib/money";
import { cn } from "@/lib/utils";
import { btnBrand, card, money } from "../ui";
import { ConnectCard, shown, useFin, useHidden } from "./shared";
import { AskButton, ToolHeader, askLink } from "./ToolPages";

// Income Boost: what comes in, a goal for extra income each month, and ways
// to earn more that fit people who moved here from Africa.

const GROUPS = [
  ["job", [["raise", TrendingUp], ["cert", BadgeCheck], ["diploma", GraduationCap], ["better", Briefcase]]],
  ["lang", [["interp", MessagesSquare], ["translate", Languages], ["tutor", BookOpen]]],
  ["side", [["drive", Bike], ["food", ChefHat], ["hair", Scissors], ["care", Baby], ["sell", ShoppingBag]]],
  ["build", [["import", Package], ["room", Home], ["freelance", Laptop], ["llc", Store]]],
];
const GROUP_COLOR = { job: "#2f7de1", lang: "#a64fd9", side: "#e0852b", build: "#0b8a5a" };
const PRESETS = [30000, 70000, 150000];

const monthName = (ym, lang) => {
  const [y, m] = ym.split("-").map(Number);
  return new Date(y, m - 1, 1).toLocaleDateString(lang, { month: "short" });
};

function IncomeCard({ v, hidden }) {
  const t = useT();
  const lang = useLang();
  const max = Math.max(...v.months.map((m) => m.cents), 1);
  return (
    <section className="rounded-[28px] bg-gradient-to-br from-[#0a6e48] via-[#0b8a5a] to-[#2fb47c] p-5 text-white shadow-[0_14px_30px_rgba(11,138,90,0.28)]">
      <p className="text-[14px] font-semibold text-white/85">{t("incMonthly")}</p>
      <p className="os-display text-[34px] font-extrabold leading-tight">{shown(hidden, money(v.monthly_cents, v.currency, lang))}</p>
      <p className="text-[12px] text-white/75">{t("incAvg")}</p>
      {v.sources.length > 0 ? (
        <ul className="mt-4 space-y-2">
          {v.sources.slice(0, 5).map((s, i) => (
            <li key={s.name} className="flex items-center justify-between gap-3 rounded-2xl bg-white/12 px-3 py-2.5">
              <span className="min-w-0">
                <span className="block truncate text-[14px] font-bold">{s.name}</span>
                <span className="block text-[11.5px] text-white/75">{t(i === 0 ? "incMain" : "incOther")}</span>
              </span>
              <span className="os-display shrink-0 text-[15px] font-extrabold">{shown(hidden, money(s.monthly_cents, v.currency, lang))}</span>
            </li>
          ))}
        </ul>
      ) : (
        <p className="mt-3 rounded-2xl bg-white/12 p-3 text-[13px] leading-snug">{t("incNone")}</p>
      )}
      {v.monthly_cents > 0 && (
        <div className="mt-4">
          <p className="text-[12px] font-semibold text-white/80">{t("incMonths")}</p>
          <div className="mt-2 flex h-20 items-end gap-2">
            {v.months.map((m) => (
              <div key={m.month} className="flex flex-1 flex-col items-center gap-1">
                <div className="w-full rounded-t-md bg-white/85" style={{ height: `${Math.max(4, (m.cents / max) * 64)}px` }} title={money(m.cents, v.currency, lang)} />
                <span className="text-[10.5px] text-white/80">{monthName(m.month, lang)}</span>
              </div>
            ))}
          </div>
        </div>
      )}
    </section>
  );
}

function GoalCard({ v, hidden, onSave }) {
  const t = useT();
  const lang = useLang();
  const [editing, setEditing] = useState(false);
  const [value, setValue] = useState("");
  const [busy, setBusy] = useState(false);
  const extra = v.sources.slice(1).reduce((n, s) => n + s.monthly_cents, 0);
  const goal = v.goal_cents;
  const pct = goal > 0 ? Math.min(100, (extra / goal) * 100) : 0;
  const open = () => {
    setValue(goal > 0 ? String(goal / 100) : "");
    setEditing(true);
  };
  const save = async (cents) => {
    setBusy(true);
    try {
      await onSave(cents);
      setEditing(false);
    } finally {
      setBusy(false);
    }
  };
  const submit = (e) => {
    e.preventDefault();
    const n = Math.round(parseFloat(value.replace(",", ".")) * 100);
    if (n > 0) save(n);
  };
  return (
    <section className={cn(card, "p-4")}>
      <div className="flex items-center justify-between gap-2">
        <h2 className="flex items-center gap-2 text-[15px] font-bold">
          <Target className="h-5 w-5 text-[#0b8a5a]" aria-hidden="true" /> {t("incGoal")}
        </h2>
        {goal > 0 && !editing && (
          <button type="button" onClick={open} className="text-[13px] font-semibold text-os-brand">
            {t("incEdit")}
          </button>
        )}
      </div>
      {goal > 0 && !editing && (
        <>
          <p className="os-display mt-2 text-[24px] font-extrabold leading-tight">
            {shown(hidden, money(extra, v.currency, lang))} <span className="text-[16px] text-os-muted">/ {shown(hidden, money(goal, v.currency, lang))}</span>
          </p>
          <p className="text-[12.5px] text-os-muted">{t("incPerMonth")}</p>
          <div className="mt-2 h-2.5 overflow-hidden rounded-full bg-os-line-soft">
            <div className="h-full rounded-full bg-[#0b8a5a]" style={{ width: `${pct}%` }} />
          </div>
          <p className="mt-2 text-[12.5px] text-os-muted">{extra >= goal ? t("incGoalReached") : t("incGoalHint")}</p>
        </>
      )}
      {goal === 0 && !editing && (
        <>
          <p className="mt-1 text-[13px] text-os-muted">{t("incGoalNone")}</p>
          <div className="mt-3 flex flex-wrap gap-2">
            {PRESETS.map((c) => (
              <button
                key={c}
                type="button"
                disabled={busy}
                onClick={() => save(c)}
                className="h-10 rounded-full border border-os-line bg-os-card px-4 text-[14px] font-semibold hover:border-[#0b8a5a]"
              >
                +{money(c, v.currency, lang)}
              </button>
            ))}
            <button type="button" onClick={open} className="h-10 rounded-full px-3 text-[14px] font-semibold text-os-brand">
              {t("incSetGoal")}…
            </button>
          </div>
        </>
      )}
      {editing && (
        <form onSubmit={submit} className="mt-3">
          <label htmlFor="income-goal" className="text-[13px] text-os-muted">
            {t("incGoal")} ({t("incPerMonth")})
          </label>
          <div className="mt-1 flex items-center gap-2">
            <input
              id="income-goal"
              inputMode="decimal"
              autoFocus
              value={value}
              onChange={(e) => setValue(e.target.value)}
              placeholder="700"
              className="h-11 min-w-0 flex-1 rounded-full border border-os-line bg-os-bg px-4 text-base outline-none focus:border-os-brand"
            />
            <button type="submit" disabled={busy || !(parseFloat(value.replace(",", ".")) > 0)} className={cn(btnBrand, "h-11 px-5")}>
              {busy ? <Loader2 className="h-4 w-4 animate-spin" /> : t("incSave")}
            </button>
          </div>
          <div className="mt-2 flex gap-3 text-[13px] font-semibold">
            <button type="button" onClick={() => setEditing(false)} className="text-os-muted">
              {t("incCancel")}
            </button>
            {goal > 0 && (
              <button type="button" disabled={busy} onClick={() => save(0)} className="text-os-danger">
                {t("incClear")}
              </button>
            )}
          </div>
        </form>
      )}
    </section>
  );
}

function Ways() {
  const t = useT();
  return (
    <section>
      <h2 className="os-display text-[19px] font-extrabold leading-tight">{t("incWays")}</h2>
      <p className="text-[13px] text-os-muted">{t("incWaysBody")}</p>
      <div className="mt-3 space-y-4">
        {GROUPS.map(([g, items]) => (
          <div key={g}>
            <h3 className="mb-2 text-[13px] font-bold uppercase tracking-wide text-os-muted">{t(`incGroup_${g}`)}</h3>
            <ul className={cn(card, "divide-y divide-os-line overflow-hidden")}>
              {items.map(([k, Icon]) => (
                <li key={k}>
                  <Link to={askLink(t(`inc_${k}Ask`), true)} className="flex items-center gap-3 p-3 transition hover:bg-os-line-soft active:bg-os-line-soft">
                    <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl" style={{ background: `${GROUP_COLOR[g]}1f`, color: GROUP_COLOR[g] }}>
                      <Icon className="h-5 w-5" aria-hidden="true" />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="block text-[14.5px] font-bold">{t(`inc_${k}`)}</span>
                      <span className="block text-[12.5px] leading-snug text-os-muted">{t(`inc_${k}Body`)}</span>
                    </span>
                    <ChevronRight className="h-5 w-5 shrink-0 text-os-muted" aria-hidden="true" />
                  </Link>
                </li>
              ))}
            </ul>
          </div>
        ))}
      </div>
    </section>
  );
}

export default function IncomePage() {
  const t = useT();
  const lang = useLang();
  const api = useApi();
  const fin = useFin({ autoRefresh: false });
  const [hidden] = useHidden();
  const [v, setV] = useState(null);
  const connected = (fin.overview?.banks || []).length > 0;
  useEffect(() => {
    api
      .finIncome(todayISO())
      .then(setV)
      .catch(() => setV(false));
  }, [api, connected]);
  const saveGoal = async (cents) => {
    await api.finIncomeGoal(cents);
    setV((x) => ({ ...x, goal_cents: cents }));
  };
  const goal = v?.goal_cents > 0 ? money(v.goal_cents, v.currency, lang) : "";

  return (
    <div className="space-y-4 pt-2">
      <ToolHeader tool="/onsave/income" title={t("incTitle")} body={t("incBody")} />

      {v === null || fin.loading ? (
        <p className="flex items-center justify-center py-6 text-os-muted">
          <Loader2 className="h-5 w-5 animate-spin" />
        </p>
      ) : v && v.connected ? (
        <>
          <IncomeCard v={v} hidden={hidden} />
          <GoalCard v={v} hidden={hidden} onSave={saveGoal} />
        </>
      ) : (
        fin.enabled && (
          <>
            <p className="text-[13px] text-os-muted">{t("incConnect")}</p>
            <ConnectCard fin={fin} compact />
          </>
        )
      )}

      <AskButton to={askLink(goal ? t("incPlanAsk", { goal }) : t("incPlanAskNoGoal"), true)}>{t("incPlan")}</AskButton>

      <Ways />

      <p className="px-2 text-center text-[11.5px] text-os-muted">{t("incNote")}</p>
    </div>
  );
}
