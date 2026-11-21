import { Link, useLocation } from "react-router-dom";
import { useT } from "@/lib/i18n";
import { cn } from "@/lib/utils";
import { DEBT_TOOL, TOOLS } from "./MonthCard";

export { DEBT_TOOL };

// AI Fin's top tabs. "Fin Tools" opens the debt payoff planner, which lists
// the other tools.
const TABS = [
  ["overview", "/onsave/fin", "finOverview"],
  ["tools", "/onsave/debt", "tabFinTools"],
  ["accounts", "/onsave/fin?tab=accounts", "finAccounts"],
  ["transactions", "/onsave/fin?tab=transactions", "finTransactions"],
];

export function FinTabs({ active }) {
  const t = useT();
  return (
    <nav aria-label="AI Fin" className="grid grid-cols-4 gap-1 rounded-full bg-os-line-soft p-1">
      {TABS.map(([k, to, label]) => (
        <Link
          key={k}
          to={to}
          replace={k !== "tools" && active !== "tools"}
          aria-current={active === k ? "page" : undefined}
          className={cn(
            "flex h-10 items-center justify-center truncate rounded-full px-1 text-[12.5px] font-semibold transition",
            active === k ? "bg-os-btn text-white shadow-sm" : "text-os-muted"
          )}
        >
          {t(label)}
        </Link>
      ))}
    </nav>
  );
}

// Every AI Fin tool, as a row of chips; the current one is highlighted.
export function ToolSwitcher() {
  const t = useT();
  const { pathname } = useLocation();
  return (
    <div className="-mx-5 flex gap-2 overflow-x-auto px-5 pb-1">
      {[DEBT_TOOL, ...TOOLS].map((x) => {
        const Icon = x.icon;
        const on = pathname.startsWith(x.to);
        return (
          <Link
            key={x.to}
            to={x.to}
            replace
            aria-current={on ? "page" : undefined}
            className={cn(
              "flex h-10 shrink-0 items-center gap-1.5 rounded-full border px-3.5 text-[13px] font-semibold transition",
              on ? "border-os-brand bg-os-brand-soft text-os-brand-ink" : "border-os-line bg-os-card text-os-ink hover:border-os-brand/40"
            )}
          >
            <Icon className="h-4 w-4" style={{ color: x.color }} aria-hidden="true" />
            {t(x.short || x.title)}
          </Link>
        );
      })}
    </div>
  );
}

// Top of every tool page: the AI Fin tabs and the tool chips.
export function ToolsNav() {
  return (
    <div className="space-y-3">
      <FinTabs active="tools" />
      <ToolSwitcher />
    </div>
  );
}
