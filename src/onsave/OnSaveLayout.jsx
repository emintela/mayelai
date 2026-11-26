import { Suspense, useCallback, useEffect, useState } from "react";
import { Navigate, NavLink, Outlet, useLocation, useNavigate } from "react-router-dom";
import { SignedIn, SignedOut } from "@clerk/clerk-react";
import { BarChart3, ChevronRight, HandCoins, Home, MessageCircle, Plus, User, Users, X } from "lucide-react";
import { useApi } from "@/lib/api";
import { useLang, useT } from "@/lib/i18n";
import { onAlertTap, refreshPush } from "@/lib/push";
import { cn } from "@/lib/utils";
import { claimRemembered } from "./memberStore";
import { Spinner, useOnSaveChrome } from "./ui";

// Full-screen flows (paying, creating a group, loan or collection) hide the tab bar.
const fullScreen = (path) => /^\/onsave\/(new|groups\/[^/]+\/pay|money\/new|money\/send|collections\/new|ask(\/[^/]+)?)\/?$/.test(path);

// The + button: a sheet with the two places to act from, onSave and Money,
// each with its quick actions.
const PLUS = [
  ["/onsave/save", Users, "tabOnSave", "plusSaveBody", "bg-os-deep text-white", [
    ["/onsave/new", "osNewGroup"],
    ["/onsave/collections/new", "osNewCollection"],
  ]],
  ["/onsave/money", HandCoins, "money", "plusMoneyBody", "bg-os-money-soft text-os-money", [
    ["/onsave/money/send?mode=request", "osmRequest"],
    ["/onsave/money/send?mode=send", "plusSendLend"],
  ]],
];

function PlusSheet({ onClose }) {
  const t = useT();
  const navigate = useNavigate();
  const go = (to) => {
    onClose();
    navigate(to);
  };
  useEffect(() => {
    const onKey = (e) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);
  return (
    <div className="fixed inset-0 z-40 flex flex-col justify-end bg-black/40" onClick={onClose}>
      <div
        role="dialog"
        aria-label={t("plusTitle")}
        onClick={(e) => e.stopPropagation()}
        className="onsave mx-auto w-full max-w-lg space-y-3 rounded-t-[28px] bg-os-bg px-5 pt-3"
        style={{ paddingBottom: "max(env(safe-area-inset-bottom), 20px)" }}
      >
        <span className="mx-auto block h-1.5 w-10 rounded-full bg-os-line" />
        <div className="flex items-center justify-between gap-3">
          <h2 className="os-display text-xl font-extrabold">{t("plusTitle")}</h2>
          <button type="button" onClick={onClose} aria-label={t("osClose")} className="inline-flex h-11 w-11 items-center justify-center rounded-full hover:bg-os-line-soft">
            <X className="h-5 w-5" />
          </button>
        </div>
        {PLUS.map(([to, Icon, title, body, tone, actions]) => (
          <section key={to} className="rounded-3xl border border-os-line bg-os-card p-3.5">
            <button type="button" onClick={() => go(to)} className="flex w-full items-center gap-3 text-left">
              <span className={cn("flex h-12 w-12 shrink-0 items-center justify-center rounded-2xl", tone)}>
                <Icon className="h-6 w-6" aria-hidden="true" />
              </span>
              <span className="min-w-0 flex-1">
                <span className="block text-[16px] font-bold">{t(title)}</span>
                <span className="block text-[12.5px] leading-snug text-os-muted">{t(body)}</span>
              </span>
              <ChevronRight className="h-5 w-5 shrink-0 text-os-muted" aria-hidden="true" />
            </button>
            <div className="mt-3 grid grid-cols-2 gap-2">
              {actions.map(([href, label]) => (
                <button
                  key={href}
                  type="button"
                  onClick={() => go(href)}
                  className="inline-flex h-11 items-center justify-center gap-1.5 rounded-full border border-os-line bg-os-bg text-[13.5px] font-semibold hover:border-os-brand/40"
                >
                  <Plus className="h-4 w-4 text-os-brand" aria-hidden="true" /> {t(label)}
                </button>
              ))}
            </div>
          </section>
        ))}
      </div>
    </div>
  );
}

// Bottom menu: Home · Chat · onSave · + · Money · AI Fin · Me.
const TABS = [
  ["/onsave", Home, "tabHome", (p) => /^\/onsave\/?$/.test(p)],
  ["/onsave/ask", MessageCircle, "tabChat", (p) => p.startsWith("/onsave/ask")],
  ["/onsave/save", Users, "tabOnSave", (p) => /^\/onsave\/(save|groups|collections|activity)/.test(p)],
  null, // the + button
  ["/onsave/money", HandCoins, "money", (p) => p.startsWith("/onsave/money")],
  ["/onsave/fin", BarChart3, "tabAiFin", (p) => /^\/onsave\/(fin|budget|alerts|debt|income|credit|scams|invest|learn|deals|subscriptions|remit)/.test(p)],
  ["/onsave/me", User, "tabMe", (p) => p.startsWith("/onsave/me")],
];

function Tab({ to, Icon, label, active }) {
  return (
    <NavLink
      to={to}
      end
      aria-current={active ? "page" : undefined}
      className={cn(
        "flex min-w-0 flex-1 flex-col items-center gap-1 rounded-xl py-1 text-[10.5px] font-medium transition",
        active ? "font-semibold text-os-brand" : "text-os-muted hover:text-os-ink"
      )}
    >
      <Icon className="h-[22px] w-[22px]" aria-hidden="true" />
      <span className="max-w-full truncate">{label}</span>
    </NavLink>
  );
}

function TabBar() {
  const t = useT();
  const { pathname } = useLocation();
  const [plus, setPlus] = useState(false);
  const closePlus = useCallback(() => setPlus(false), []);
  return (
    <>
    {plus && <PlusSheet onClose={closePlus} />}
    <nav
      aria-label="Mayel'AI"
      className="fixed inset-x-0 bottom-0 z-20 mx-auto max-w-lg border-t border-os-line bg-os-card/95 backdrop-blur-md"
      style={{ paddingBottom: "max(env(safe-area-inset-bottom), 10px)" }}
    >
      <div className="flex items-center px-1 pt-2">
        {TABS.map((tab) =>
          tab ? (
            <Tab key={tab[0]} to={tab[0]} Icon={tab[1]} label={t(tab[2])} active={tab[3](pathname)} />
          ) : (
            <span key="plus" className="flex flex-1 justify-center">
              <button
                type="button"
                onClick={() => setPlus(true)}
                aria-label={t("plusTitle")}
                aria-haspopup="dialog"
                aria-expanded={plus}
                className="-mt-1 inline-flex h-12 w-12 items-center justify-center rounded-full bg-os-btn text-white shadow-[0_8px_20px_rgba(90,63,212,0.35)] transition active:scale-95"
              >
                <Plus className={cn("h-6 w-6 transition", plus && "rotate-45")} strokeWidth={2.4} aria-hidden="true" />
              </button>
            </span>
          )
        )}
      </div>
    </nav>
    </>
  );
}

function Shell() {
  const api = useApi();
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const [ready, setReady] = useState(false);
  const lang = useLang();
  useEffect(() => {
    claimRemembered(api).finally(() => setReady(true));
  }, [api]);
  // Alerts already on: keep the server's copy and its language up to date.
  useEffect(() => {
    refreshPush(api, lang);
  }, [api, lang]);
  // Phone app: tapping an alert opens its page.
  useEffect(() => onAlertTap(navigate), [navigate]);
  useEffect(() => {
    window.scrollTo(0, 0);
  }, [pathname]);
  const tabs = !fullScreen(pathname);
  return (
    <div className="onsave min-h-dvh">
      <div className={cn("mx-auto flex min-h-dvh max-w-lg flex-col px-5", tabs ? "pb-32" : "pb-8")} style={{ paddingTop: "max(env(safe-area-inset-top), 20px)" }}>
        {ready ? (
          <Suspense fallback={<Spinner />}>
            <Outlet />
          </Suspense>
        ) : (
          <Spinner />
        )}
      </div>
      {tabs && <TabBar />}
    </div>
  );
}

export default function OnSaveLayout() {
  useOnSaveChrome();
  return (
    <>
      <SignedIn>
        <Shell />
      </SignedIn>
      <SignedOut>
        <Navigate to="/onsave/welcome" replace />
      </SignedOut>
    </>
  );
}
