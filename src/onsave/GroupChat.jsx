import { Fragment, useCallback, useEffect, useRef, useState } from "react";
import { useParams } from "react-router-dom";
import { Bell, BellOff, ImagePlus, Loader2, Pin, PinOff, Reply, Send, Trash2, X } from "lucide-react";
import { errorText, useApi } from "@/lib/api";
import { useLang, useT } from "@/lib/i18n";
import { cn } from "@/lib/utils";
import { Avatar, ErrorNote, Spinner, TopBar, iconBtn } from "./ui";

// Group chat: the organizer and members with an account talk in their group.
// New messages arrive by polling while the page is open.

const POLL_MS = 8000;
const EMOJI = ["👍", "❤️", "😂", "🙏", "🎉", "😮"];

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

// Shrinks a picked photo on the phone (at most 1600px, JPEG) so it uploads
// fast and stays under the server's size limit.
async function shrinkPhoto(file) {
  const url = URL.createObjectURL(file);
  try {
    const img = await new Promise((resolve, reject) => {
      const i = new Image();
      i.onload = () => resolve(i);
      i.onerror = reject;
      i.src = url;
    });
    for (const [side, quality] of [
      [1600, 0.82],
      [1600, 0.7],
      [1200, 0.7],
      [900, 0.65],
    ]) {
      const scale = Math.min(1, side / Math.max(img.naturalWidth, img.naturalHeight));
      const canvas = document.createElement("canvas");
      canvas.width = Math.round(img.naturalWidth * scale);
      canvas.height = Math.round(img.naturalHeight * scale);
      canvas.getContext("2d").drawImage(img, 0, 0, canvas.width, canvas.height);
      const blob = await new Promise((r) => canvas.toBlob(r, "image/jpeg", quality));
      if (blob && blob.size <= 880 * 1024) return blob;
    }
    throw new Error("too large");
  } finally {
    URL.revokeObjectURL(url);
  }
}

// Photos load with the person's sign-in, then show from memory.
const photoCache = new Map();
function ChatImage({ api, groupId, m, onOpen }) {
  const [src, setSrc] = useState(() => photoCache.get(m.id) || null);
  useEffect(() => {
    if (src) return;
    let live = true;
    api
      .groupPhoto(groupId, m.id)
      .then((blob) => {
        const u = URL.createObjectURL(blob);
        photoCache.set(m.id, u);
        if (live) setSrc(u);
      })
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [api, groupId, m.id, src]);
  const w = Math.min(240, m.photo.width);
  const h = Math.round((w * m.photo.height) / m.photo.width);
  return (
    <button
      type="button"
      onClick={(e) => {
        e.stopPropagation();
        if (src) onOpen(src);
      }}
      className="block overflow-hidden rounded-2xl bg-os-line-soft"
      style={{ width: w, height: Math.min(h, 320) }}
    >
      {src && <img src={src} alt="" className="h-full w-full object-cover" />}
    </button>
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
  const filePick = useRef(null);
  const [photo, setPhoto] = useState(null); // { blob, url } waiting to be sent
  const [viewer, setViewer] = useState(null);
  const [replyTo, setReplyTo] = useState(null); // the message being answered
  const [pinned, setPinned] = useState([]);
  const [pinIdx, setPinIdx] = useState(0);
  const [organizer, setOrganizer] = useState(false);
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
        setPinned(p.pinned || []);
        setOrganizer(!!p.organizer);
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

  const pickPhoto = async (e) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    setError(null);
    try {
      const blob = await shrinkPhoto(file);
      setPhoto((old) => {
        if (old) URL.revokeObjectURL(old.url);
        return { blob, url: URL.createObjectURL(blob) };
      });
    } catch {
      setError(t("chatPhotoError"));
    }
  };

  const send = async (e) => {
    e?.preventDefault();
    const body = text.trim();
    if ((!body && !photo) || busy) return;
    setBusy(true);
    setError(null);
    try {
      const m = photo ? await api.postGroupPhoto(id, photo.blob, body, replyTo?.id) : await api.postGroupMessage(id, body, replyTo?.id);
      if (photo) photoCache.set(m.id, photo.url);
      setMsgs((cur) => [...(cur || []), m]);
      setText("");
      setPhoto(null);
      setReplyTo(null);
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

  const react = async (m, emoji, on) => {
    setPicked(null);
    try {
      const r = await api.reactToMessage(id, m.id, emoji, on);
      setMsgs((cur) => cur.map((x) => (x.id === m.id ? { ...x, reactions: r.reactions } : x)));
    } catch (err) {
      setError(errorText(err));
    }
  };

  const togglePin = async (m) => {
    setPicked(null);
    try {
      await api.pinMessage(id, m.id, !m.pinned);
      await refresh();
    } catch (err) {
      setError(errorText(err));
    }
  };
  const showMessage = (mid) => document.getElementById(`msg-${mid}`)?.scrollIntoView({ block: "center", behavior: "smooth" });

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
        {pinned.length > 0 && (
          <div className="mt-2 flex items-center gap-2 rounded-2xl border border-os-line bg-os-card px-3 py-2">
            <Pin className="h-4 w-4 shrink-0 text-os-brand" aria-hidden="true" />
            <button type="button" onClick={() => showMessage(pinned[pinIdx % pinned.length].id)} className="min-w-0 flex-1 text-left text-[13px]">
              <span className="block font-semibold">
                {t("chatPinned")}
                {pinned.length > 1 && <span className="font-normal text-os-muted"> · {(pinIdx % pinned.length) + 1}/{pinned.length}</span>}
              </span>
              <span className="block truncate text-os-muted">
                {pinned[pinIdx % pinned.length].photo && "📷 "}
                {pinned[pinIdx % pinned.length].body || t("chatPhoto")}
              </span>
            </button>
            {pinned.length > 1 && (
              <button type="button" onClick={() => setPinIdx((i) => i + 1)} className="shrink-0 rounded-full px-2 py-1 text-[12px] font-semibold text-os-brand hover:bg-os-line-soft">
                {t("chatNextPin")}
              </button>
            )}
          </div>
        )}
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
              <div id={`msg-${m.id}`} className={cn("flex items-end gap-2", m.mine && "justify-end", !sameAuthor && "pt-1.5")}>
                {!m.mine && (sameAuthor ? <span className="w-8 shrink-0" /> : <Avatar name={m.author_name} size={32} />)}
                <div className={cn("flex max-w-[78%] flex-col", m.mine ? "items-end" : "items-start")}>
                  {!m.mine && !sameAuthor && <span className="mb-0.5 px-1 text-[12px] font-semibold text-os-muted">{m.author_name}</span>}
                  <div
                    role="button"
                    tabIndex={0}
                    aria-label={t("chatReact")}
                    aria-expanded={picked === m.id}
                    onClick={() => setPicked(picked === m.id ? null : m.id)}
                    onKeyDown={(e) => (e.key === "Enter" || e.key === " ") && (e.preventDefault(), setPicked(picked === m.id ? null : m.id))}
                    className={cn(
                      "whitespace-pre-wrap break-words rounded-[20px] px-3.5 py-2 text-left text-[15px] leading-snug",
                      m.mine ? "rounded-br-md bg-os-btn text-white" : "rounded-bl-md border border-os-line bg-os-card text-os-ink",
                      m.photo && "p-1.5",
                      "cursor-pointer"
                    )}
                  >
                    {m.reply_to && (
                      <span className={cn("mb-1.5 block rounded-xl px-2.5 py-1.5 text-[13px] leading-snug", m.mine ? "bg-white/15" : "bg-os-line-soft")}>
                        <span className={cn("block font-semibold", m.mine ? "text-white" : "text-os-brand-ink")}>{m.reply_to.author_name}</span>
                        <span className={cn("line-clamp-2", m.mine ? "text-white/85" : "text-os-muted")}>
                          {m.reply_to.photo && "📷 "}
                          {m.reply_to.body || (m.reply_to.photo ? t("chatPhoto") : "")}
                        </span>
                      </span>
                    )}
                    {m.photo && <ChatImage api={api} groupId={id} m={m} onOpen={setViewer} />}
                    {m.body && (
                      <span className={m.photo ? "block px-2 pt-1.5" : ""}>
                        <Body text={m.body} names={names.concat(group?.you?.name || [])} mine={m.mine} />
                      </span>
                    )}
                    <span className={cn("ml-2 align-bottom text-[10.5px]", m.mine ? "text-white/70" : "text-os-muted")}>
                      {m.pinned && <Pin className="mr-0.5 inline h-3 w-3" aria-label={t("chatPinned")} />}
                      {timeOf(m.created_at, lang)}
                    </span>
                  </div>
                  {m.reactions?.length > 0 && (
                    <div className="-mt-1 flex flex-wrap gap-1 px-1">
                      {m.reactions.map((r) => (
                        <button
                          key={r.emoji}
                          type="button"
                          onClick={() => react(m, r.emoji, !r.mine)}
                          aria-pressed={r.mine}
                          className={cn(
                            "inline-flex h-7 items-center gap-1 rounded-full border px-2 text-[13px] font-semibold",
                            r.mine ? "border-os-brand bg-os-brand-soft text-os-brand-ink" : "border-os-line bg-os-card text-os-muted"
                          )}
                        >
                          <span aria-hidden="true">{r.emoji}</span>
                          {r.count}
                        </button>
                      ))}
                    </div>
                  )}
                  {picked === m.id && (
                    <div className="mt-1 flex flex-wrap items-center gap-1">
                      <div role="group" aria-label={t("chatReact")} className="flex gap-0.5 rounded-full border border-os-line bg-os-card p-1 shadow-sm">
                        {EMOJI.map((e) => {
                          const mine = m.reactions?.some((r) => r.emoji === e && r.mine);
                          return (
                            <button
                              key={e}
                              type="button"
                              onClick={() => react(m, e, !mine)}
                              aria-pressed={!!mine}
                              className={cn("flex h-9 w-9 items-center justify-center rounded-full text-[20px] transition active:scale-90", mine ? "bg-os-brand-soft" : "hover:bg-os-line-soft")}
                            >
                              {e}
                            </button>
                          );
                        })}
                      </div>
                      <button
                        type="button"
                        onClick={() => {
                          setReplyTo(m);
                          setPicked(null);
                          input.current?.focus();
                        }}
                        className="inline-flex items-center gap-1 rounded-full px-2 py-1 text-[12px] font-semibold text-os-brand hover:bg-os-line-soft"
                      >
                        <Reply className="h-3.5 w-3.5" /> {t("chatReply")}
                      </button>
                      {organizer && (
                        <button
                          type="button"
                          onClick={() => togglePin(m)}
                          className="inline-flex items-center gap-1 rounded-full px-2 py-1 text-[12px] font-semibold text-os-brand hover:bg-os-line-soft"
                        >
                          {m.pinned ? <PinOff className="h-3.5 w-3.5" /> : <Pin className="h-3.5 w-3.5" />} {t(m.pinned ? "chatUnpin" : "chatPin")}
                        </button>
                      )}
                      {m.can_delete && (
                        <button type="button" onClick={() => remove(m)} className="inline-flex items-center gap-1 rounded-full px-2 py-1 text-[12px] font-semibold text-os-danger hover:bg-os-line-soft">
                          <Trash2 className="h-3.5 w-3.5" /> {t("chatDelete")}
                        </button>
                      )}
                    </div>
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
      {replyTo && (
        <div className="sticky bottom-[76px] z-10 mb-2 flex items-center gap-3 rounded-2xl border border-os-line bg-os-card px-3 py-2 shadow-lg">
          <Reply className="h-4 w-4 shrink-0 text-os-brand" aria-hidden="true" />
          <span className="min-w-0 flex-1 text-[13px]">
            <span className="block font-semibold">{t("chatReplyingTo", { name: replyTo.author_name })}</span>
            <span className="block truncate text-os-muted">{replyTo.body || (replyTo.photo ? `📷 ${t("chatPhoto")}` : "")}</span>
          </span>
          <button type="button" onClick={() => setReplyTo(null)} aria-label={t("chatReplyCancel")} className="inline-flex h-9 w-9 items-center justify-center rounded-full hover:bg-os-line-soft">
            <X className="h-4 w-4" />
          </button>
        </div>
      )}
      {photo && (
        <div className="sticky bottom-[76px] z-10 mb-2 flex items-center gap-3 rounded-2xl border border-os-line bg-os-card p-2 shadow-lg">
          <img src={photo.url} alt="" className="h-16 w-16 rounded-xl object-cover" />
          <span className="flex-1 text-[13px] text-os-muted">{t("chatPhotoReady")}</span>
          <button type="button" onClick={() => setPhoto(null)} aria-label={t("chatPhotoRemove")} className="inline-flex h-10 w-10 items-center justify-center rounded-full hover:bg-os-line-soft">
            <X className="h-5 w-5" />
          </button>
        </div>
      )}
      {viewer && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/90 p-4" onClick={() => setViewer(null)}>
          <img src={viewer} alt="" className="max-h-full max-w-full rounded-lg object-contain" />
          <button type="button" onClick={() => setViewer(null)} aria-label={t("osClose")} className="absolute right-4 top-4 inline-flex h-11 w-11 items-center justify-center rounded-full bg-white/15 text-white" style={{ marginTop: "env(safe-area-inset-top)" }}>
            <X className="h-6 w-6" />
          </button>
        </div>
      )}
      <form
        onSubmit={send}
        className="sticky bottom-0 -mx-5 flex items-end gap-2 border-t border-os-line bg-os-bg/95 px-5 pt-3 backdrop-blur"
        style={{ paddingBottom: "max(env(safe-area-inset-bottom), 12px)" }}
      >
        <input ref={filePick} type="file" accept="image/*" className="hidden" onChange={pickPhoto} />
        <button
          type="button"
          onClick={() => filePick.current?.click()}
          aria-label={t("chatAddPhoto")}
          className="inline-flex h-12 w-12 shrink-0 items-center justify-center rounded-full border border-os-line bg-os-card text-os-brand hover:bg-os-line-soft"
        >
          <ImagePlus className="h-5 w-5" />
        </button>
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
        <button type="submit" disabled={busy || (!text.trim() && !photo)} aria-label={t("fdSend")} className="inline-flex h-12 w-12 shrink-0 items-center justify-center rounded-full bg-os-btn text-white disabled:opacity-40">
          {busy ? <Loader2 className="h-5 w-5 animate-spin" /> : <Send className="h-5 w-5" />}
        </button>
      </form>
    </div>
  );
}
