import { Suspense, useCallback, useEffect, useState } from "react";
import { Navigate, NavLink, Outlet, useLocation, useNavigate } from "react-router-dom";
import { SignedIn, SignedOut } from "@clerk/clerk-react";
import { Activity, ArrowLeftRight, BarChart3, ChevronRight, Gift, Globe, HandCoins, HandHeart, Home, MessageCircle, Plus, User, Users, X } from "lucide-react";
import { useApi } from "@/lib/api";
import { useLang, useT } from "@/lib/i18n";
import { onAlertTap, refreshPush } from "@/lib/push";
import { cn } from "@/lib/utils";
import { claimRemembered } from "./memberStore";
import { Spinner, useOnSaveChrome } from "./ui";

// Full-screen flows (paying, creating a group, loan or collection) hide the tab bar.
const fullScreen = (path) => /^\/onsave\/(new|groups\/[^/]+\/(pay|chat)|money\/new|money\/send|collections\/new|ask(\/[^/]+)?)\/?$/.test(path);

// The + button: money with people (pay or request, lend, ask for help, give),
// a new likelemba, and sending money home. Collections are no longer offered
// here; existing ones stay reachable from their links.
const PLUS_PEOPLE = [
  ["/onsave/money", ArrowLeftRight, "plusPayRequest", "plusPayRequestBody", "bg-os-btn text-white"],
  ["/onsave/money/send?mode=send&kind=lend", HandCoins, "plusLend", "plusLendBody", "bg-[#1d4f8a] text-white"],
  ["/onsave/money/send?mode=request&kind=help", HandHeart, "plusHelp", "plusHelpBody", "bg-[#8f1d38] text-white"],
  ["/onsave/money/send?mode=send&kind=gift", Gift, "plusGive", "plusGiveBody", "bg-os-warn text-white"],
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
        <h3 className="text-xs font-semibold uppercase tracking-[0.08em] text-os-muted">{t("plusPeople")}</h3>
        <div className="grid grid-cols-2 gap-2.5">
          {PLUS_PEOPLE.map(([to, Icon, title, body, tone]) => (
            <button
              key={to}
              type="button"
              onClick={() => go(to)}
              className="flex flex-col items-start gap-2 rounded-2xl border border-os-line bg-os-card p-3.5 text-left transition hover:border-os-brand/40 active:scale-[0.98]"
            >
              <span className={cn("flex h-10 w-10 items-center justify-center rounded-xl", tone)}>
                <Icon className="h-5 w-5" aria-hidden="true" />
              </span>
              <span className="text-[15px] font-bold">{t(title)}</span>
              <span className="text-[12.5px] leading-snug text-os-muted">{t(body)}</span>
            </button>
          ))}
        </div>
        <h3 className="pt-1 text-xs font-semibold uppercase tracking-[0.08em] text-os-muted">{t("plusGroups")}</h3>
        <button type="button" onClick={() => go("/onsave/new")} className="flex w-full items-center gap-3 rounded-2xl border border-os-line bg-os-card p-3.5 text-left hover:border-os-brand/40">
          <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-os-deep text-white">
            <Users className="h-5 w-5" aria-hidden="true" />
          </span>
          <span className="min-w-0 flex-1">
            <span className="block text-[15px] font-bold">{t("plusNewLikelemba")}</span>
            <span className="block text-[12.5px] leading-snug text-os-muted">{t("plusNewLikelembaBody")}</span>
          </span>
          <ChevronRight className="h-5 w-5 shrink-0 text-os-muted" aria-hidden="true" />
        </button>
        <button type="button" onClick={() => go("/onsave/remit")} className="flex w-full items-center gap-3 rounded-2xl bg-os-deep p-3.5 text-left text-white">
          <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-white/10 text-os-mint">
            <Globe className="h-5 w-5" aria-hidden="true" />
          </span>
          <span className="min-w-0 flex-1">
            <span className="block text-[15px] font-bold">{t("plusSendHome")}</span>
            <span className="block text-[12.5px] leading-snug text-os-deep-muted">{t("plusSendHomeBody")}</span>
          </span>
          <ChevronRight className="h-5 w-5 shrink-0 text-os-deep-muted" aria-hidden="true" />
        </button>
      </div>
    </div>
  );
}

// Bottom menu: Home · Chat · AI Fin · + · Activity · onSave · Me. Activity
// holds the feed and Money; onSave holds the savings groups.
const TABS = [
  ["/onsave", Home, "tabHome", (p) => /^\/onsave\/?$/.test(p)],
  ["/onsave/ask", MessageCircle, "tabChat", (p) => p.startsWith("/onsave/ask")],
  ["/onsave/fin", BarChart3, "tabAiFin", (p) => /^\/onsave\/(fin|budget|alerts|debt|income|credit|scams|invest|learn|deals|subscriptions|remit)/.test(p)],
  null, // the + button
  ["/onsave/activity", Activity, "osActivity", (p) => /^\/onsave\/(activity|money|collections)/.test(p)],
  ["/onsave/save", Users, "tabOnSave", (p) => /^\/onsave\/(save|groups)/.test(p)],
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
