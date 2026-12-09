import { Fragment, useCallback, useEffect, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { useUser } from "@clerk/clerk-react";
import { Check, EyeOff, HandCoins, Heart, Loader2, Lock, MessageCircle, Plus, Send, ShieldCheck, Trash2, Users, X } from "lucide-react";
import { errorText, useApi } from "@/lib/api";
import { useLang, useT } from "@/lib/i18n";
import { cn } from "@/lib/utils";
import { Avatar, ErrorNote, Spinner, btnBrand, card, iconBtn, money } from "./ui";

// Activity: one Venmo-style feed of requests, loans, gifts, help and
// likelemba rounds, with the person's groups on top. Privacy is applied by the
// server; this page only words what it receives.

const SEEN = "onsave.activitySeen";
export function lastSeenActivity() {
  try {
    return localStorage.getItem(SEEN) || "";
  } catch {
    return "";
  }
}

export const VISIBILITIES = ["everyone", "hide_name", "private"];
const VIS_ICON = { everyone: Users, hide_name: EyeOff, private: Lock };
const FILTERS = [
  ["all", "fdFilterAll"],
  ["friends", "fdFilterFriends"],
  ["groups", "fdFilterGroups"],
  ["mine", "fdFilterMine"],
];

// ---------- wording ----------

function sentenceKey(it) {
  const you = it.who_you ? "You" : it.with_you ? "WithYou" : "";
  if (it.group) return { joined: "fdJoined", paid: "fdPaid", payout: "fdPayout" }[it.kind] + (it.who_you ? "You" : "");
  if (it.kind === "help_post") return it.who_you ? "fdHelpPostYou" : "fdHelpPost";
  if (it.kind === "gift") return "fdGift" + you;
  if (it.kind === "repaid") return "fdRepaid" + you;
  const base = { borrow: "fdBorrow", help: "fdHelp", owed: "fdOwed" }[it.kind] || "fdOwed";
  return base + (it.done ? "Done" : "Open") + you;
}

// Fills a sentence, names in bold; a hidden person is "Someone".
function Sentence({ it }) {
  const t = useT();
  const template = t(sentenceKey(it));
  const name = (n, hidden, first) => (hidden || !n ? <span className="font-semibold text-os-muted">{t(first ? "fdSomeone" : "fdSomeoneLower")}</span> : <b className="font-semibold">{n}</b>);
  const parts = template.split(/(\{\w+\})/);
  return (
    <>
      {parts.map((p, i) => {
        const first = i === 1 && parts[0] === "";
        if (p === "{who}") return <Fragment key={i}>{name(it.who, it.who_hidden, first)}</Fragment>;
        if (p === "{with}") return <Fragment key={i}>{name(it.with, it.with_hidden, first)}</Fragment>;
        if (p === "{group}") return <b key={i} className="font-semibold">{it.group_name}</b>;
        if (p === "{n}") return <Fragment key={i}>{it.round ?? ""}</Fragment>;
        return <Fragment key={i}>{p}</Fragment>;
      })}
    </>
  );
}

// Who receives / pays, to sign your own amounts.
function direction(it) {
  const receiver = it.group ? (it.kind === "payout" ? "who" : "") : ["gift", "repaid"].includes(it.kind) ? "with" : "who";
  const payer = it.group ? (it.kind === "paid" ? "who" : "") : ["gift", "repaid"].includes(it.kind) ? "who" : "with";
  const you = (side) => (side === "who" ? it.who_you : side === "with" ? it.with_you : false);
  if (!it.mine || !it.done) return 0;
  if (you(receiver)) return 1;
  if (you(payer)) return -1;
  return 0;
}

function when(at, lang) {
  const d = new Date(at);
  const locale = lang === "fr" ? "fr-FR" : "en-US";
  const mins = Math.round((Date.now() - d.getTime()) / 60000);
  if (mins < 60) return lang === "fr" ? `${Math.max(mins, 1)} min` : `${Math.max(mins, 1)}m`;
  if (mins < 24 * 60) return lang === "fr" ? `${Math.round(mins / 60)} h` : `${Math.round(mins / 60)}h`;
  if (mins < 6 * 24 * 60) return d.toLocaleDateString(locale, { weekday: "short" });
  return d.toLocaleDateString(locale, { day: "numeric", month: "short" });
}

const TAG_TONE = {
  borrow: "bg-[#e7f1fb] text-[#1d4f8a] dark:bg-[#1d2a44] dark:text-[#9cc3f0]",
  repaid: "bg-os-money-soft text-os-money",
  help: "bg-[#fbebeb] text-[#8f1d38] dark:bg-[#3a1a24] dark:text-[#f2a5b6]",
  help_post: "bg-[#fbebeb] text-[#8f1d38] dark:bg-[#3a1a24] dark:text-[#f2a5b6]",
  owed: "bg-os-brand-soft text-os-brand-ink",
  gift: "bg-os-warn-soft text-os-warn",
  group: "bg-os-money-soft text-os-money",
};

// ---------- privacy ----------

function Sheet({ title, onClose, children }) {
  useEffect(() => {
    const onKey = (e) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);
  const t = useT();
  return (
    <div className="fixed inset-0 z-40 flex flex-col justify-end bg-black/40" onClick={onClose}>
      <div
        role="dialog"
        aria-label={title}
        onClick={(e) => e.stopPropagation()}
        className="onsave mx-auto max-h-[92dvh] w-full max-w-lg space-y-3 overflow-y-auto rounded-t-[28px] bg-os-bg px-5 pt-3"
        style={{ paddingBottom: "max(env(safe-area-inset-bottom), 20px)" }}
      >
        <span className="mx-auto block h-1.5 w-10 rounded-full bg-os-line" />
        <div className="flex items-center justify-between gap-3">
          <h2 className="os-display text-xl font-extrabold">{title}</h2>
          <button type="button" onClick={onClose} aria-label={t("osClose")} className="inline-flex h-11 w-11 items-center justify-center rounded-full hover:bg-os-line-soft">
            <X className="h-5 w-5" />
          </button>
        </div>
        {children}
      </div>
    </div>
  );
}

function VisChoice({ v, selected, onPick, title, body }) {
  const Icon = VIS_ICON[v] || ShieldCheck;
  return (
    <button
      type="button"
      role="radio"
      aria-checked={selected}
      onClick={() => onPick(v)}
      className={cn(
        "flex w-full items-start gap-3 rounded-2xl border p-3.5 text-left transition",
        selected ? "border-os-brand bg-os-brand-soft" : "border-os-line bg-os-card hover:border-os-brand/40"
      )}
    >
      <span className={cn("flex h-10 w-10 shrink-0 items-center justify-center rounded-xl", selected ? "bg-os-btn text-white" : "bg-os-line-soft text-os-ink")}>
        <Icon className="h-5 w-5" aria-hidden="true" />
      </span>
      <span className="min-w-0 flex-1">
        <span className="block text-[15px] font-semibold">{title}</span>
        {body && <span className="mt-0.5 block text-[13px] leading-snug text-os-muted">{body}</span>}
      </span>
      {selected && <Check className="mt-2 h-5 w-5 shrink-0 text-os-brand" aria-hidden="true" />}
    </button>
  );
}

export function PrivacySheet({ settings, onClose, onSaved }) {
  const t = useT();
  const api = useApi();
  const [vis, setVis] = useState(settings?.visibility || "hide_name");
  const [amounts, setAmounts] = useState(!!settings?.show_amounts);
  const [alertHelp, setAlertHelp] = useState(settings?.alert_friend_help !== false);
  const [alertActivity, setAlertActivity] = useState(!!settings?.alert_friend_activity);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(null);
  const save = async () => {
    setBusy(true);
    setError(null);
    try {
      onSaved(
        await api.saveFeedSettings({ visibility: vis, show_amounts: amounts, alert_friend_help: alertHelp, alert_friend_activity: alertActivity })
      );
      onClose();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Sheet title={t("fdPrivTitle")} onClose={onClose}>
      <p className="text-[13px] leading-snug text-os-muted">{t("fdPrivBody")}</p>
      <div role="radiogroup" aria-label={t("fdPrivTitle")} className="space-y-2">
        {VISIBILITIES.map((v) => (
          <VisChoice key={v} v={v} selected={vis === v} onPick={setVis} title={t(`fdVis_${v}`)} body={t(`fdVisBody_${v}`)} />
        ))}
      </div>
      <label className={cn("flex items-center gap-3 rounded-2xl border border-os-line bg-os-card p-3.5", vis === "private" && "opacity-50")}>
        <span className="min-w-0 flex-1">
          <span className="block text-[15px] font-semibold">{t("fdShowAmounts")}</span>
          <span className="block text-[13px] text-os-muted">{t("fdShowAmountsBody")}</span>
        </span>
        <input
          type="checkbox"
          role="switch"
          disabled={vis === "private"}
          checked={amounts && vis !== "private"}
          onChange={(e) => setAmounts(e.target.checked)}
          className="h-6 w-11 shrink-0 cursor-pointer accent-[#0b7a55]"
        />
      </label>
      <h3 className="pt-1 text-xs font-semibold uppercase tracking-[0.08em] text-os-muted">{t("fdAlerts")}</h3>
      {[
        ["fdAlertHelp", "fdAlertHelpBody", alertHelp, setAlertHelp],
        ["fdAlertActivity", "fdAlertActivityBody", alertActivity, setAlertActivity],
      ].map(([title, body, on, set]) => (
        <label key={title} className="flex items-center gap-3 rounded-2xl border border-os-line bg-os-card p-3.5">
          <span className="min-w-0 flex-1">
            <span className="block text-[15px] font-semibold">{t(title)}</span>
            <span className="block text-[13px] text-os-muted">{t(body)}</span>
          </span>
          <input type="checkbox" role="switch" checked={on} onChange={(e) => set(e.target.checked)} className="h-6 w-11 shrink-0 cursor-pointer accent-[#5a3fd4]" />
        </label>
      ))}
      <ErrorNote>{error}</ErrorNote>
      <button type="button" onClick={save} disabled={busy} className={cn(btnBrand, "w-full")}>
        {t("fdSave")}
      </button>
    </Sheet>
  );
}

function ItemPrivacySheet({ it, settings, onClose, onChanged }) {
  const t = useT();
  const api = useApi();
  const [error, setError] = useState(null);
  const current = it.privacy_own ? it.privacy : "";
  const pick = async (v) => {
    setError(null);
    try {
      await api.setRequestFeed(it.request_id, v);
      onChanged();
      onClose();
    } catch (e) {
      setError(errorText(e));
    }
  };
  return (
    <Sheet title={t("fdItemPriv")} onClose={onClose}>
      <div role="radiogroup" aria-label={t("fdItemPriv")} className="space-y-2">
        <VisChoice v="" selected={current === ""} onPick={pick} title={`${t("fdItemDefault")} · ${t(`fdShort_${settings?.visibility || "hide_name"}`)}`} />
        {VISIBILITIES.map((v) => (
          <VisChoice key={v} v={v} selected={current === v} onPick={pick} title={t(`fdShort_${v}`)} body={t(`fdVisBody_${v}`)} />
        ))}
      </div>
      <ErrorNote>{error}</ErrorNote>
    </Sheet>
  );
}

function CommentsSheet({ it, onClose, onCount }) {
  const t = useT();
  const api = useApi();
  const lang = useLang();
  const { user } = useUser();
  const [list, setList] = useState(null);
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(null);
  useEffect(() => {
    api
      .feedComments(it.id)
      .then((d) => setList(d.comments))
      .catch((e) => setError(errorText(e)));
  }, [api, it.id]);
  const send = async (e) => {
    e.preventDefault();
    if (!text.trim()) return;
    setBusy(true);
    setError(null);
    try {
      const c = await api.addFeedComment(it.id, text.trim(), user?.firstName || "");
      setList((l) => [...(l || []), c]);
      setText("");
      onCount(1);
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  };
  const remove = async (c) => {
    try {
      await api.deleteFeedComment(c.id);
      setList((l) => l.filter((x) => x.id !== c.id));
      onCount(-1);
    } catch (err) {
      setError(errorText(err));
    }
  };
  return (
    <Sheet title={t("fdComments")} onClose={onClose}>
      <p className="text-[13px] leading-snug">
        <Sentence it={it} />
      </p>
      <div className="max-h-[45vh] space-y-3 overflow-y-auto">
        {!list && !error && <Spinner />}
        {list?.length === 0 && <p className="py-4 text-center text-sm text-os-muted">{t("fdNoComments")}</p>}
        {list?.map((c) => (
          <div key={c.id} className="flex gap-2.5">
            {c.author_hidden ? (
              <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-os-line-soft text-os-muted">
                <EyeOff className="h-4 w-4" aria-hidden="true" />
              </span>
            ) : (
              <Avatar name={c.author} size={32} />
            )}
            <div className="min-w-0 flex-1 rounded-2xl bg-os-card px-3 py-2">
              <p className="text-[13px]">
                <b className="font-semibold">{c.author_you ? t("fdYou") : c.author_hidden ? t("fdSomeone") : c.author}</b>
                <span className="text-os-muted"> · {when(c.at, lang)}</span>
              </p>
              <p className="whitespace-pre-wrap break-words text-[14.5px] leading-snug">{c.body}</p>
            </div>
            {c.can_delete && (
              <button type="button" onClick={() => remove(c)} aria-label={t("fdDelete")} className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-full text-os-muted hover:bg-os-line-soft hover:text-os-danger">
                <Trash2 className="h-4 w-4" />
              </button>
            )}
          </div>
        ))}
      </div>
      <ErrorNote>{error}</ErrorNote>
      <form onSubmit={send} className="flex items-end gap-2">
        <label className="sr-only" htmlFor="feed-comment">
          {t("fdCommentPh")}
        </label>
        <textarea
          id="feed-comment"
          rows={1}
          maxLength={300}
          value={text}
          onChange={(e) => setText(e.target.value)}
          placeholder={t("fdCommentPh")}
          className="min-h-12 flex-1 resize-none rounded-2xl border border-os-line bg-os-card px-4 py-3 text-base outline-none focus:border-os-brand focus:ring-2 focus:ring-os-brand/25"
        />
        <button type="submit" disabled={busy || !text.trim()} aria-label={t("fdSend")} className="inline-flex h-12 w-12 shrink-0 items-center justify-center rounded-full bg-os-btn text-white disabled:opacity-40">
          {busy ? <Loader2 className="h-5 w-5 animate-spin" /> : <Send className="h-5 w-5" />}
        </button>
      </form>
      <p className="text-center text-[11.5px] leading-snug text-os-muted">{t("fdCommentsNote")}</p>
    </Sheet>
  );
}

// ---------- parts ----------

function GroupsStrip({ groups }) {
  const t = useT();
  const live = groups.filter((g) => g.status === "active" || g.status === "forming");
  return (
    <section aria-label={t("fdYourGroups")} className="space-y-2.5">
      <div className="flex items-baseline justify-between">
        <h2 className="text-xs font-semibold uppercase tracking-[0.08em] text-os-muted">{t("fdYourGroups")}</h2>
        {groups.length > 0 && (
          <Link to="/onsave/groups" className="text-[13px] font-semibold text-os-brand hover:underline">
            {t("osSeeAll")}
          </Link>
        )}
      </div>
      <div className="-mx-5 flex gap-3 overflow-x-auto px-5 pb-1 [scrollbar-width:none]">
        {live.slice(0, 10).map((g) => {
          const total = g.rounds?.length || 0;
          const done = g.rounds?.filter((r) => r.paid_out).length || 0;
          return (
            <Link key={g.id} to={`/onsave/groups/${g.id}`} className="flex w-[72px] shrink-0 flex-col items-center gap-1.5 text-center">
              <span className={cn("flex h-[62px] w-[62px] items-center justify-center rounded-full border-[3px] p-[3px]", g.status === "active" ? "border-os-mint" : "border-os-warn/60")}>
                <span className="flex h-full w-full items-center justify-center rounded-full bg-os-deep font-['Montserrat',sans-serif] text-[15px] font-extrabold text-white">
                  {g.name
                    .split(/\s+/)
                    .slice(0, 2)
                    .map((w) => w[0]?.toUpperCase())
                    .join("")}
                </span>
              </span>
              <span className="line-clamp-2 text-[12px] font-semibold leading-tight">{g.name}</span>
              <span className="-mt-1 text-[11px] text-os-muted">{g.status === "active" && total ? `${done}/${total}` : t(`osStatus_${g.status}`)}</span>
            </Link>
          );
        })}
        <Link to="/onsave/new" className="flex w-[72px] shrink-0 flex-col items-center gap-1.5 text-center">
          <span className="flex h-[62px] w-[62px] items-center justify-center rounded-full border-2 border-dashed border-os-line bg-os-card text-os-brand">
            <Plus className="h-6 w-6" aria-hidden="true" />
          </span>
          <span className="text-[12px] font-semibold leading-tight">{t("fdNewGroup")}</span>
        </Link>
      </div>
    </section>
  );
}

function Leading({ it }) {
  if (it.group) {
    const initials = (it.group_name || "?")
      .split(/\s+/)
      .slice(0, 2)
      .map((w) => w[0]?.toUpperCase())
      .join("");
    return <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl bg-os-deep text-[13px] font-extrabold text-white">{initials}</span>;
  }
  if (it.kind === "help_post") return <Avatar name={it.who} size={44} />;
  // The other side when it's you, else the person who acted.
  const showWith = it.who_you || (it.who_hidden && !it.with_hidden);
  const name = showWith ? it.with : it.who;
  const hidden = showWith ? it.with_hidden : it.who_hidden;
  if (hidden || !name)
    return (
      <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-full bg-os-line-soft text-os-muted">
        <EyeOff className="h-5 w-5" aria-hidden="true" />
      </span>
    );
  return <Avatar name={name} size={44} />;
}

function HelpPostBox({ it, onHelp, onClose }) {
  const t = useT();
  const lang = useLang();
  const goal = it.amount_cents || 0;
  const raised = it.raised_cents || 0;
  const pct = goal ? Math.min(100, Math.round((raised / goal) * 100)) : 0;
  return (
    <div className="space-y-2 pb-2 pl-[68px] pr-4">
      <div className="flex items-baseline justify-between gap-2 text-[13px]">
        <span className="font-semibold">{t("fdRaised", { raised: money(raised, it.currency, lang), goal: money(goal, it.currency, lang) })}</span>
        <span className="text-os-muted">{it.open ? (it.helpers ? t("fdHelpers", { n: it.helpers }) : "") : t("fdClosed")}</span>
      </div>
      <div className="h-2 overflow-hidden rounded-full bg-os-line-soft">
        <div className="h-full rounded-full bg-[#8f1d38]" style={{ width: `${pct}%` }} />
      </div>
      {it.open && !it.mine && (
        <div className="flex gap-2 pt-1">
          <button type="button" onClick={() => onHelp(it)} className="inline-flex h-10 flex-1 items-center justify-center rounded-full bg-os-btn text-sm font-bold text-white">
            {it.link ? t("fdYourAnswer") : t("fdHelpBtn")}
          </button>
          {!it.link && (
            <button type="button" onClick={() => onHelp(it)} className="inline-flex h-10 flex-1 items-center justify-center rounded-full border border-os-line bg-os-card text-sm font-semibold">
              {t("osmLendInstead")}
            </button>
          )}
        </div>
      )}
      {it.open && it.mine && (
        <button type="button" onClick={() => onClose(it)} className="inline-flex h-9 items-center rounded-full border border-os-line bg-os-card px-4 text-[13px] font-semibold text-os-muted hover:text-os-ink">
          {t("fdClosePost")}
        </button>
      )}
    </div>
  );
}

function FeedRow({ it, onPrivacy, onLike, onComments, onHelp, onClosePost }) {
  const t = useT();
  const lang = useLang();
  const dir = direction(it);
  const tag = it.group ? "group" : it.kind;
  const body = (
    <>
      <Leading it={it} />
      <span className="min-w-0 flex-1">
        <span className="flex items-start gap-2">
          <span className="min-w-0 flex-1 text-[15px] leading-snug">
            <Sentence it={it} />
          </span>
          {it.amount_cents != null && it.kind !== "help_post" && (
            <span className={cn("shrink-0 whitespace-nowrap text-[15px] font-bold", dir > 0 ? "text-os-money" : dir < 0 ? "text-os-ink" : "text-os-muted")}>
              {dir > 0 ? "+" : dir < 0 ? "−" : ""}
              {money(it.amount_cents, it.currency, lang)}
            </span>
          )}
        </span>
        <span className="mt-1 flex flex-wrap items-center gap-1.5 text-xs text-os-muted">
          <span>{when(it.at, lang)}</span>
          <span aria-hidden="true">·</span>
          <span className={cn("rounded-full px-2 py-0.5 text-[11px] font-bold", TAG_TONE[tag])}>{t(`fdTag_${tag}`)}</span>
          {it.group && it.round ? <span>· {t("fdRound", { n: it.round })}</span> : null}
          {it.needs_you && <span className="rounded-full bg-os-warn-soft px-2 py-0.5 text-[11px] font-bold text-os-warn">{t("fdNeedsYou")}</span>}
        </span>
        {it.note && <span className="mt-1.5 block text-[15px] leading-snug">{it.note}</span>}
      </span>
    </>
  );
  const Icon = VIS_ICON[it.privacy] || ShieldCheck;
  return (
    <li className="border-b border-os-line-soft last:border-b-0">
      {it.link && it.kind !== "help_post" ? (
        <Link to={it.link} className="flex gap-3 px-4 pb-2 pt-3.5 transition hover:bg-os-line-soft">
          {body}
        </Link>
      ) : (
        <div className="flex gap-3 px-4 pb-2 pt-3.5">{body}</div>
      )}
      {it.kind === "help_post" && <HelpPostBox it={it} onHelp={onHelp} onClose={onClosePost} />}
      <div className="flex items-center gap-1 pb-2 pl-[68px] pr-4">
        <button
          type="button"
          onClick={() => onLike(it)}
          aria-pressed={!!it.liked}
          aria-label={t(it.liked ? "fdUnlike" : "fdLike")}
          className={cn("inline-flex h-9 items-center gap-1.5 rounded-full px-2 text-[13px] font-semibold transition hover:bg-os-line-soft", it.liked ? "text-[#d9467f]" : "text-os-muted")}
        >
          <Heart className="h-[18px] w-[18px]" fill={it.liked ? "currentColor" : "none"} aria-hidden="true" />
          {it.likes > 0 && <span>{it.likes}</span>}
        </button>
        <button
          type="button"
          onClick={() => onComments(it)}
          aria-label={t("fdComments")}
          className="inline-flex h-9 items-center gap-1.5 rounded-full px-2 text-[13px] font-semibold text-os-muted transition hover:bg-os-line-soft"
        >
          <MessageCircle className="h-[18px] w-[18px]" aria-hidden="true" />
          {it.comments > 0 && <span>{it.comments}</span>}
        </button>
        <span className="flex-1" />
        {it.request_id && (
          <button
            type="button"
            onClick={() => onPrivacy(it)}
            aria-label={`${t("fdItemPriv")} ${t(`fdShort_${it.privacy}`)}`}
            className="inline-flex h-8 items-center gap-1.5 rounded-full border border-os-line bg-os-card px-3 text-xs font-semibold text-os-muted hover:text-os-ink"
          >
            <Icon className="h-3.5 w-3.5" aria-hidden="true" /> {t(`fdShort_${it.privacy}`)}
          </button>
        )}
      </div>
    </li>
  );
}

// ---------- page ----------

export default function Activity() {
  const api = useApi();
  const t = useT();
  const { user } = useUser();
  const myName = user?.firstName || "";
  const navigate = useNavigate();
  const [params, setParams] = useSearchParams();
  const [filter, setFilter] = useState("all");
  const [feed, setFeed] = useState(null);
  const [groups, setGroups] = useState(null);
  const [error, setError] = useState(null);
  const [privacy, setPrivacy] = useState(params.get("privacy") === "1");
  const [itemPriv, setItemPriv] = useState(null);
  const [commentsFor, setCommentsFor] = useState(null);

  const load = useCallback(() => {
    api
      .feed(filter)
      .then((d) => {
        setFeed(d);
        try {
          const newest = d.items.reduce((m, it) => (it.at > m ? it.at : m), "");
          if (newest && newest > lastSeenActivity()) localStorage.setItem(SEEN, newest);
        } catch {
          /* ignore */
        }
      })
      .catch((e) => setError(errorText(e)));
  }, [api, filter]);
  useEffect(load, [load]);
  useEffect(() => {
    api
      .myGroups()
      .then((d) => setGroups(d.groups))
      .catch(() => setGroups([]));
  }, [api]);

  const closePrivacy = useCallback(() => {
    setPrivacy(false);
    if (params.get("privacy")) setParams({}, { replace: true });
  }, [params, setParams]);
  const closeItem = useCallback(() => setItemPriv(null), []);
  const closeComments = useCallback(() => setCommentsFor(null), []);
  const patch = useCallback((id, fn) => setFeed((f) => (f ? { ...f, items: f.items.map((x) => (x.id === id ? fn(x) : x)) } : f)), []);
  const like = useCallback(
    (it) => {
      const liked = !it.liked;
      patch(it.id, (x) => ({ ...x, liked, likes: Math.max(0, (x.likes || 0) + (liked ? 1 : -1)) }));
      api
        .likeItem(it.id, liked, myName)
        .then((r) => patch(it.id, (x) => ({ ...x, liked: r.liked, likes: r.likes })))
        .catch(() => patch(it.id, (x) => ({ ...x, liked: it.liked, likes: it.likes })));
    },
    [api, patch, myName]
  );
  const help = useCallback(
    (it) => {
      if (it.link) return navigate(it.link);
      api
        .respondHelpPost(it.help_post_id, myName)
        .then((r) => navigate(`/r/${r.token}`))
        .catch((e) => setError(errorText(e)));
    },
    [api, myName, navigate]
  );
  const closePost = useCallback(
    (it) => {
      api
        .closeHelpPost(it.help_post_id)
        .then(load)
        .catch((e) => setError(errorText(e)));
    },
    [api, load]
  );
  const countComments = useCallback((d) => commentsFor && patch(commentsFor.id, (x) => ({ ...x, comments: Math.max(0, (x.comments || 0) + d) })), [commentsFor, patch]);
  const settings = feed?.settings;
  const items = feed?.items ?? [];

  return (
    <div className="space-y-4 pt-2">
      <header className="flex items-center gap-2">
        <h1 className="os-display flex-1 text-[28px] font-extrabold">{t("osActivity")}</h1>
        <Link to="/onsave/money" aria-label={t("fdMoney")} className={iconBtn}>
          <HandCoins className="h-5 w-5" />
        </Link>
        <button type="button" onClick={() => setPrivacy(true)} aria-label={t("fdPrivacy")} className={iconBtn}>
          <ShieldCheck className="h-5 w-5" />
        </button>
      </header>

      {groups && <GroupsStrip groups={groups} />}

      {settings && !settings.chosen && (
        <section className={cn(card, "flex items-center gap-3 p-4")}>
          <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl bg-os-brand-soft text-os-brand">
            <ShieldCheck className="h-5 w-5" aria-hidden="true" />
          </span>
          <span className="min-w-0 flex-1">
            <span className="block text-[15px] font-semibold">{t("fdPrompt")}</span>
            <span className="block text-[13px] leading-snug text-os-muted">{t("fdPromptBody")}</span>
          </span>
          <button type="button" onClick={() => setPrivacy(true)} className="inline-flex h-10 shrink-0 items-center rounded-full bg-os-btn px-4 text-sm font-semibold text-white">
            {t("fdChoose")}
          </button>
        </section>
      )}

      <div role="tablist" aria-label={t("osActivity")} className="grid grid-cols-4 gap-1 rounded-2xl bg-os-line-soft p-1">
        {FILTERS.map(([id, key]) => (
          <button
            key={id}
            role="tab"
            aria-selected={filter === id}
            onClick={() => setFilter(id)}
            className={cn("h-10 rounded-xl text-[13px] font-semibold transition", filter === id ? "bg-os-card text-os-ink shadow-sm" : "text-os-muted hover:text-os-ink")}
          >
            {t(key)}
          </button>
        ))}
      </div>

      <ErrorNote>{error}</ErrorNote>
      {!feed && !error && <Spinner />}
      {feed && items.length === 0 && <p className="px-4 py-10 text-center text-sm text-os-muted">{t(filter === "friends" ? "fdEmptyFriends" : "fdEmpty")}</p>}
      {items.length > 0 && (
        <ul className={cn(card, "overflow-hidden")}>
          {items.map((it) => (
            <FeedRow key={it.id} it={it} onPrivacy={setItemPriv} onLike={like} onComments={setCommentsFor} onHelp={help} onClosePost={closePost} />
          ))}
        </ul>
      )}
      <p className="px-2 text-center text-xs leading-relaxed text-os-muted">{t("fdFooter")}</p>

      {privacy && settings && (
        <PrivacySheet
          settings={settings}
          onClose={closePrivacy}
          onSaved={(s) => {
            setFeed((f) => ({ ...f, settings: s }));
            load();
          }}
        />
      )}
      {commentsFor && <CommentsSheet it={commentsFor} onClose={closeComments} onCount={countComments} />}
      {itemPriv && <ItemPrivacySheet it={itemPriv} settings={settings} onClose={closeItem} onChanged={load} />}
    </div>
  );
}
