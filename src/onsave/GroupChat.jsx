import { Fragment, useCallback, useEffect, useRef, useState } from "react";
import { useParams } from "react-router-dom";
import { Bell, BellOff, Loader2, Send, Trash2 } from "lucide-react";
import { errorText, useApi } from "@/lib/api";
import { useLang, useT } from "@/lib/i18n";
import { cn } from "@/lib/utils";
import { Avatar, ErrorNote, Spinner, TopBar, iconBtn } from "./ui";

// Group chat: the organizer and members with an account talk in their group.
// New messages arrive by polling while the page is open.

const POLL_MS = 8000;

function dayLabel(at, lang, t) {
  const d = new Date(at);
  const today = new Date();
  const y = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1);
  if (d.toDateString() === today.toDateString()) return t("osToday");
  if (d.toDateString() === y.toDateString()) return t("chatYesterday");
  return d.toLocaleDateString(lang === "fr" ? "fr-FR" : "en-US", { weekday: "long", day: "numeric", month: "long" });
}

const timeOf = (at, lang) => new Date(at).toLocaleTimeString(lang === "fr" ? "fr-FR" : "en-US", { hour: "2-digit", minute: "2-digit" });

const escapeRe = (x) => x.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

// Shows @Name mentions of group members in bold.
function Body({ text, names, mine }) {
  if (!names.length || !text.includes("@")) return text;
  const re = new RegExp(`(@(?:${[...names].sort((a, b) => b.length - a.length).map(escapeRe).join("|")}))(?![\\p{L}\\p{N}_])`, "giu");
  const parts = text.split(re);
  return parts.map((p, i) =>
    i % 2 === 1 ? (
      <b key={i} className={mine ? "font-bold text-white" : "font-bold text-os-brand"}>
        {p}
      </b>
    ) : (
      p
    )
  );
}

// The "@…" being typed at the end of the message, if any.
function mentionQuery(text) {
  const m = text.match(/(?:^|\s)@([^\s@]{0,30}(?: [^\s@]{0,30})?)$/u);
  return m ? m[1] : null;
}

// Newest page replaces what we had for those times; older pages stay.
function merge(older, latest) {
  const seen = new Set(latest.map((m) => m.id));
  const oldest = latest[0]?.created_at;
  return [...older.filter((m) => !seen.has(m.id) && (!oldest || m.created_at < oldest)), ...latest];
}

export default function GroupChat() {
  const { id } = useParams();
  const api = useApi();
  const t = useT();
  const lang = useLang();
  const [group, setGroup] = useState(null);
  const [msgs, setMsgs] = useState(null);
  const [more, setMore] = useState(false);
  const [muted, setMuted] = useState(false);
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(null);
  const [gone, setGone] = useState(false);
  const [picked, setPicked] = useState(null);
  const input = useRef(null);
  const bottom = useRef(null);
  const list = useRef(null);
  const nearBottom = useRef(true);
  const loaded = useRef(false);

  const refresh = useCallback(() => {
    return api
      .groupMessages(id)
      .then((p) => {
        setMsgs((cur) => merge(cur || [], p.messages));
        setMuted(p.muted);
        if (!loaded.current) {
          loaded.current = true;
          setMore(p.more);
        }
      })
      .catch((e) => {
        if (e?.response?.status === 404) setGone(true);
        else setError(errorText(e));
      });
  }, [api, id]);

  useEffect(() => {
    api.myGroup(id).then(setGroup).catch(() => {});
    refresh();
    const timer = setInterval(() => document.visibilityState === "visible" && refresh(), POLL_MS);
    return () => clearInterval(timer);
  }, [api, id, refresh]);

  // Stay at the bottom when new messages come in (unless reading older ones).
  useEffect(() => {
    if (nearBottom.current) bottom.current?.scrollIntoView({ block: "end" });
  }, [msgs]);
  useEffect(() => {
    const onScroll = () => {
      nearBottom.current = window.innerHeight + window.scrollY >= document.body.scrollHeight - 120;
    };
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);

  const send = async (e) => {
    e?.preventDefault();
    const body = text.trim();
    if (!body || busy) return;
    setBusy(true);
    setError(null);
    try {
      const m = await api.postGroupMessage(id, body);
      setMsgs((cur) => [...(cur || []), m]);
      setText("");
      nearBottom.current = true;
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  };

  const older = async () => {
    if (!msgs?.length) return;
    try {
      const p = await api.groupMessages(id, msgs[0].created_at);
      nearBottom.current = false;
      setMsgs((cur) => [...p.messages.filter((m) => !cur.some((x) => x.id === m.id)), ...cur]);
      setMore(p.more);
    } catch (err) {
      setError(errorText(err));
    }
  };

  const remove = async (m) => {
    try {
      await api.deleteGroupMessage(id, m.id);
      setMsgs((cur) => cur.filter((x) => x.id !== m.id));
      setPicked(null);
    } catch (err) {
      setError(errorText(err));
    }
  };

  const toggleMute = async () => {
    try {
      const r = await api.setChatMute(id, !muted);
      setMuted(r.muted);
    } catch (err) {
      setError(errorText(err));
    }
  };

  // Everyone in the group, for @mentions (your own name left out).
  const names = group
    ? [...new Set([...(group.members || []).map((x) => x.name), group.owner_name].filter((n) => n && n !== group.you?.name))]
    : [];
  const q = mentionQuery(text);
  const suggestions = q === null ? [] : names.filter((n) => n.toLowerCase().startsWith(q.toLowerCase())).slice(0, 5);
  const pickMention = (name) => {
    setText((cur) => cur.replace(/@[^\s@]{0,30}(?: [^\s@]{0,30})?$/u, `@${name} `));
    input.current?.focus();
  };

  if (gone)
    return (
      <div className="space-y-4 pt-2">
        <TopBar back="/onsave/save" />
        <p className="py-10 text-center text-sm text-os-muted">{t("chatNoAccess")}</p>
      </div>
    );

  return (
    <div className="flex min-h-[calc(100dvh-40px)] flex-col pt-2">
      <div className="sticky top-0 z-10 -mx-5 bg-os-bg/95 px-5 pb-3 backdrop-blur" style={{ paddingTop: "max(env(safe-area-inset-top), 0px)" }}>
        <TopBar back={`/onsave/groups/${id}`}>
          <button type="button" onClick={toggleMute} aria-pressed={muted} aria-label={t(muted ? "chatUnmute" : "chatMute")} className={iconBtn}>
            {muted ? <BellOff className="h-5 w-5 text-os-muted" /> : <Bell className="h-5 w-5" />}
          </button>
        </TopBar>
        <h1 className="os-display mt-2 truncate text-[22px] font-extrabold leading-tight">{group?.name || t("chatTitle")}</h1>
        <p className="text-xs text-os-muted">{muted ? t("chatMutedNote") : t("chatNote")}</p>
      </div>

      <div ref={list} className="flex-1 space-y-1.5 pb-4">
        {more && (
          <button type="button" onClick={older} className="mx-auto block py-2 text-[13px] font-semibold text-os-brand">
            {t("chatOlder")}
          </button>
        )}
        {!msgs && !error && <Spinner />}
        {msgs?.length === 0 && <p className="py-12 text-center text-sm text-os-muted">{t("chatEmpty")}</p>}
        {msgs?.map((m, i) => {
          const prev = msgs[i - 1];
          const newDay = !prev || new Date(prev.created_at).toDateString() !== new Date(m.created_at).toDateString();
          const sameAuthor = prev && !newDay && prev.author_name === m.author_name && prev.mine === m.mine;
          return (
            <Fragment key={m.id}>
              {newDay && <p className="py-3 text-center text-[11.5px] font-semibold uppercase tracking-[0.06em] text-os-muted">{dayLabel(m.created_at, lang, t)}</p>}
              <div className={cn("flex items-end gap-2", m.mine && "justify-end", !sameAuthor && "pt-1.5")}>
                {!m.mine && (sameAuthor ? <span className="w-8 shrink-0" /> : <Avatar name={m.author_name} size={32} />)}
                <div className={cn("flex max-w-[78%] flex-col", m.mine ? "items-end" : "items-start")}>
                  {!m.mine && !sameAuthor && <span className="mb-0.5 px-1 text-[12px] font-semibold text-os-muted">{m.author_name}</span>}
                  <button
                    type="button"
                    onClick={() => m.can_delete && setPicked(picked === m.id ? null : m.id)}
                    className={cn(
                      "whitespace-pre-wrap break-words rounded-[20px] px-3.5 py-2 text-left text-[15px] leading-snug",
                      m.mine ? "rounded-br-md bg-os-btn text-white" : "rounded-bl-md border border-os-line bg-os-card text-os-ink",
                      !m.can_delete && "cursor-default"
                    )}
                  >
                    <Body text={m.body} names={names.concat(group?.you?.name || [])} mine={m.mine} />
                    <span className={cn("ml-2 align-bottom text-[10.5px]", m.mine ? "text-white/70" : "text-os-muted")}>{timeOf(m.created_at, lang)}</span>
                  </button>
                  {picked === m.id && (
                    <button type="button" onClick={() => remove(m)} className="mt-1 inline-flex items-center gap-1 rounded-full px-2 py-1 text-[12px] font-semibold text-os-danger hover:bg-os-line-soft">
                      <Trash2 className="h-3.5 w-3.5" /> {t("chatDelete")}
                    </button>
                  )}
                </div>
              </div>
            </Fragment>
          );
        })}
        <div ref={bottom} />
      </div>

      {error && (
        <div className="pb-2">
          <ErrorNote>{error}</ErrorNote>
        </div>
      )}
      {suggestions.length > 0 && (
        <div role="listbox" aria-label={t("chatMentionPick")} className="sticky bottom-[76px] z-10 -mx-1 mb-1 overflow-hidden rounded-2xl border border-os-line bg-os-card shadow-lg">
          {suggestions.map((n) => (
            <button
              key={n}
              type="button"
              role="option"
              aria-selected="false"
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => pickMention(n)}
              className="flex w-full items-center gap-2.5 px-3 py-2.5 text-left text-[15px] hover:bg-os-line-soft"
            >
              <Avatar name={n} size={28} />
              <span className="truncate font-semibold">{n}</span>
            </button>
          ))}
        </div>
      )}
      <form
        onSubmit={send}
        className="sticky bottom-0 -mx-5 flex items-end gap-2 border-t border-os-line bg-os-bg/95 px-5 pt-3 backdrop-blur"
        style={{ paddingBottom: "max(env(safe-area-inset-bottom), 12px)" }}
      >
        <label htmlFor="chat-input" className="sr-only">
          {t("chatPlaceholder")}
        </label>
        <textarea
          ref={input}
          id="chat-input"
          rows={1}
          maxLength={1000}
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !e.shiftKey) {
              e.preventDefault();
              send();
            }
          }}
          placeholder={t("chatPlaceholder")}
          className="max-h-32 min-h-12 flex-1 resize-none rounded-3xl border border-os-line bg-os-card px-4 py-3 text-base outline-none focus:border-os-brand focus:ring-2 focus:ring-os-brand/25"
        />
        <button type="submit" disabled={busy || !text.trim()} aria-label={t("fdSend")} className="inline-flex h-12 w-12 shrink-0 items-center justify-center rounded-full bg-os-btn text-white disabled:opacity-40">
          {busy ? <Loader2 className="h-5 w-5 animate-spin" /> : <Send className="h-5 w-5" />}
        </button>
      </form>
    </div>
  );
}
