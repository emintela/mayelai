import { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { useAuth } from "@clerk/clerk-react";
import {
  ArrowRight,
  BarChart3,
  Bell,
  Check,
  ChevronDown,
  Gauge,
  HandCoins,
  HeartHandshake,
  Landmark,
  Lock,
  Menu,
  MessageCircle,
  Pause,
  PieChart,
  Play,
  Send,
  ShieldCheck,
  Sparkles,
  TrendingDown,
  X,
} from "lucide-react";
import { setLang, useLang } from "@/lib/i18n";
import { cn } from "@/lib/utils";
import { authURL } from "@/onsave/Welcome";
import { landingEn, landingFr } from "./landingStrings";

// mayelai.com: what onSave and AI Fin are, with the app's own screens.

const useL = () => (useLang() === "fr" ? landingFr : landingEn);
const shot = (name, lang) => `/landing/${name}${lang === "fr" ? "-fr" : ""}.webp`;

// Where "try it" goes: the app when signed in, else sign-up that comes back to it.
function useAppLink(path = "/onsave") {
  const { isSignedIn } = useAuth();
  return isSignedIn ? path : authURL("sign-up", path);
}

// Fades a section in once it scrolls into view.
function Reveal({ as: Tag = "div", className, delay = 0, children, ...rest }) {
  const ref = useRef(null);
  const [shown, setShown] = useState(false);
  useEffect(() => {
    const el = ref.current;
    if (!el || typeof IntersectionObserver === "undefined") return setShown(true);
    const io = new IntersectionObserver(
      ([e]) => {
        if (e.isIntersecting) {
          setShown(true);
          io.disconnect();
        }
      },
      { rootMargin: "0px 0px -8% 0px" }
    );
    io.observe(el);
    return () => io.disconnect();
  }, []);
  return (
    <Tag ref={ref} data-shown={shown || undefined} style={{ transitionDelay: `${delay}ms` }} className={cn("lp-reveal", className)} {...rest}>
      {children}
    </Tag>
  );
}

function Phone({ src, alt, className, eager }) {
  return (
    <div className={cn("relative rounded-[46px] bg-[#0e0a1c] p-[9px] shadow-[0_40px_80px_-20px_rgba(20,10,60,0.55)] ring-1 ring-white/10", className)}>
      <div className="relative overflow-hidden rounded-[38px] bg-os-bg">
        <img src={src} alt={alt} width="390" height="844" loading={eager ? "eager" : "lazy"} decoding="async" className="block aspect-[390/844] w-full object-cover object-top" />
        <span className="absolute left-1/2 top-2 h-[22px] w-[34%] -translate-x-1/2 rounded-full bg-[#0e0a1c]" aria-hidden="true" />
      </div>
    </div>
  );
}

function Logo({ light }) {
  return (
    <Link to="/" className="flex items-center gap-2" aria-label="Mayel'AI">
      <img src="/logo1.png" alt="" className="h-9 w-9 rounded-xl object-contain" />
      <span className={cn("os-display text-[21px] font-extrabold tracking-tight", light ? "text-white" : "text-os-ink")}>Mayel&apos;AI</span>
    </Link>
  );
}

function Lang({ light }) {
  const lang = useLang();
  return (
    <div className={cn("inline-flex rounded-full p-0.5 text-xs font-semibold", light ? "bg-white/10" : "bg-os-line-soft")}>
      {["en", "fr"].map((code) => (
        <button
          key={code}
          type="button"
          onClick={() => setLang(code)}
          aria-pressed={lang === code}
          className={cn(
            "rounded-full px-2.5 py-1 uppercase transition",
            lang === code ? (light ? "bg-white text-os-deep" : "bg-os-card text-os-ink shadow-sm") : light ? "text-white/70 hover:text-white" : "text-os-muted"
          )}
        >
          {code}
        </button>
      ))}
    </div>
  );
}

function Nav() {
  const L = useL();
  const { isSignedIn } = useAuth();
  const app = useAppLink();
  const [open, setOpen] = useState(false);
  const [solid, setSolid] = useState(false);
  useEffect(() => {
    const on = () => setSolid(window.scrollY > 24);
    on();
    window.addEventListener("scroll", on, { passive: true });
    return () => window.removeEventListener("scroll", on);
  }, []);
  const links = [
    ["#how", L.nav.how],
    ["#features", L.nav.features],
    ["#likelemba", L.nav.tontine],
    ["#pricing", L.nav.pricing],
    ["#faq", L.nav.faq],
  ];
  const light = !solid && !open;
  return (
    <header className={cn("fixed inset-x-0 top-0 z-50 transition-colors duration-300", solid || open ? "border-b border-os-line bg-os-bg/85 backdrop-blur-xl" : "bg-transparent")}>
      <nav className="mx-auto flex h-16 max-w-6xl items-center justify-between gap-4 px-4 sm:px-6">
        <Logo light={light} />
        <div className="hidden items-center gap-7 lg:flex">
          {links.map(([href, label]) => (
            <a key={href} href={href} className={cn("text-[14px] font-medium transition", light ? "text-white/80 hover:text-white" : "text-os-muted hover:text-os-ink")}>
              {label}
            </a>
          ))}
        </div>
        <div className="flex items-center gap-2">
          <span className="hidden sm:block">
            <Lang light={light} />
          </span>
          {!isSignedIn && (
            <Link to={authURL("sign-in")} className={cn("hidden rounded-full px-3 py-2 text-[14px] font-semibold sm:block", light ? "text-white" : "text-os-ink")}>
              {L.nav.signIn}
            </Link>
          )}
          <Link to={app} className="hidden rounded-full bg-os-mint px-4 py-2.5 text-[14px] font-bold text-[#08402b] shadow-sm transition hover:brightness-105 sm:block">
            {isSignedIn ? L.nav.open : L.nav.try}
          </Link>
          <button
            type="button"
            onClick={() => setOpen((o) => !o)}
            aria-label={L.nav.menu}
            aria-expanded={open}
            className={cn("inline-flex h-10 w-10 items-center justify-center rounded-full lg:hidden", light ? "text-white" : "text-os-ink")}
          >
            {open ? <X className="h-5 w-5" /> : <Menu className="h-5 w-5" />}
          </button>
        </div>
      </nav>
      {open && (
        <div className="border-t border-os-line bg-os-bg px-4 pb-5 pt-2 lg:hidden">
          {links.map(([href, label]) => (
            <a key={href} href={href} onClick={() => setOpen(false)} className="block border-b border-os-line py-3 text-[16px] font-semibold text-os-ink">
              {label}
            </a>
          ))}
          <div className="mt-4 flex items-center justify-between gap-3">
            <Lang />
            {!isSignedIn && (
              <Link to={authURL("sign-in")} className="text-[15px] font-semibold text-os-ink">
                {L.nav.signIn}
              </Link>
            )}
          </div>
          <Link to={app} className="mt-4 flex h-12 items-center justify-center rounded-full bg-os-btn text-[15px] font-bold text-white">
            {isSignedIn ? L.nav.open : L.nav.try}
          </Link>
        </div>
      )}
    </header>
  );
}

function AppleMark(props) {
  return (
    <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" {...props}>
      <path d="M16.37 12.6c-.02-2.2 1.8-3.26 1.88-3.31-1.03-1.5-2.62-1.7-3.18-1.73-1.35-.14-2.64.8-3.33.8-.69 0-1.74-.78-2.86-.76-1.47.02-2.83.86-3.59 2.17-1.53 2.66-.39 6.6 1.1 8.76.73 1.06 1.6 2.24 2.73 2.2 1.1-.04 1.51-.71 2.84-.71 1.32 0 1.7.71 2.86.69 1.18-.02 1.93-1.07 2.65-2.13.84-1.22 1.18-2.41 1.2-2.47-.03-.01-2.3-.88-2.3-3.51ZM14.2 6.13c.6-.73 1.01-1.75.9-2.76-.87.04-1.92.58-2.54 1.31-.56.65-1.05 1.69-.92 2.68.97.08 1.96-.49 2.56-1.23Z" />
    </svg>
  );
}

function PlayMark(props) {
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" {...props}>
      <path d="M4 3.2v17.6c0 .5.5.8.9.6l9.7-9.4L4.9 2.6c-.4-.2-.9.1-.9.6Z" fill="#3fc48e" />
      <path d="m14.6 12 3-2.9-12.7-6.5 9.7 9.4Z" fill="#8c76f0" />
      <path d="m14.6 12-9.7 9.4 12.7-6.5-3-2.9Z" fill="#f3b6cc" />
      <path d="m17.6 9.1 3 1.6c.7.4.7 1.3 0 1.7l-3 1.5-3-2.9 3-1.9Z" fill="#e9c9a8" />
    </svg>
  );
}

function StoreBadges({ light, className }) {
  const L = useL();
  const badge = cn(
    "inline-flex h-12 items-center gap-2.5 rounded-xl px-3.5 text-left",
    light ? "bg-white/10 text-white ring-1 ring-white/15" : "bg-os-ink text-os-bg dark:bg-os-card dark:text-os-ink dark:ring-1 dark:ring-os-line"
  );
  return (
    <div className={cn("flex flex-wrap gap-2.5", className)}>
      <span className={badge} title={L.store.soon}>
        <AppleMark className="h-6 w-6" />
        <span className="leading-tight">
          <span className="block text-[10px] font-medium uppercase tracking-wide opacity-70">{L.store.soon}</span>
          <span className="block text-[15px] font-semibold">{L.store.apple}</span>
        </span>
      </span>
      <span className={badge} title={L.store.soon}>
        <PlayMark className="h-6 w-6" />
        <span className="leading-tight">
          <span className="block text-[10px] font-medium uppercase tracking-wide opacity-70">{L.store.soon}</span>
          <span className="block text-[15px] font-semibold">{L.store.google}</span>
        </span>
      </span>
    </div>
  );
}

function Hero() {
  const L = useL();
  const lang = useLang();
  const app = useAppLink();
  return (
    <section className="relative overflow-hidden bg-[#1a1240] pb-20 pt-28 text-white sm:pt-32 lg:pb-28">
      <div className="pointer-events-none absolute inset-0" aria-hidden="true">
        <div className="absolute -left-40 -top-40 h-[520px] w-[520px] rounded-full bg-[#5a3fd4] opacity-50 blur-[120px]" />
        <div className="absolute -right-32 top-40 h-[440px] w-[440px] rounded-full bg-[#3fc48e] opacity-25 blur-[120px]" />
        <div className="absolute inset-0 bg-[radial-gradient(circle_at_1px_1px,rgba(255,255,255,0.08)_1px,transparent_0)] [background-size:28px_28px]" />
      </div>
      <div className="relative mx-auto grid max-w-6xl items-center gap-14 px-4 sm:px-6 lg:grid-cols-[1.1fr_0.9fr]">
        <div>
          <Reveal>
            <span className="inline-flex items-center gap-2 rounded-full bg-white/10 px-3 py-1.5 text-[13px] font-semibold text-os-mint ring-1 ring-white/15">
              <Sparkles className="h-4 w-4" aria-hidden="true" /> {L.hero.badge}
            </span>
          </Reveal>
          <Reveal as="h1" delay={80} className={cn("os-display mt-6 font-extrabold leading-[1.04] tracking-tight", lang === "fr" ? "text-[38px] sm:text-[50px] lg:text-[54px]" : "text-[42px] sm:text-[58px] lg:text-[64px]")}>
            <span className="block">{L.hero.title1}</span>
            <span className="block">{L.hero.title2}</span>
            <span className="block bg-gradient-to-r from-[#3fc48e] via-[#9fe3c4] to-[#c9c1ee] bg-clip-text text-transparent">{L.hero.title3}</span>
          </Reveal>
          <Reveal as="p" delay={160} className="mt-6 max-w-xl text-[17px] leading-relaxed text-[#d6d0f2] sm:text-[18px]">
            {L.hero.body}
          </Reveal>
          <Reveal delay={240} className="mt-8 flex flex-col gap-3 sm:flex-row sm:flex-wrap">
            <Link to={app} className="group inline-flex h-14 items-center justify-center gap-2 whitespace-nowrap rounded-full bg-os-mint px-7 text-[16px] font-bold text-[#08402b] shadow-[0_10px_30px_-8px_rgba(63,196,142,0.7)] transition hover:brightness-105">
              {L.hero.cta} <ArrowRight className="h-5 w-5 transition group-hover:translate-x-0.5" aria-hidden="true" />
            </Link>
            <a href="#how" className="inline-flex h-14 items-center justify-center gap-2 whitespace-nowrap rounded-full px-6 text-[16px] font-semibold text-white ring-1 ring-white/25 transition hover:bg-white/10">
              <Play className="h-4 w-4 fill-current" aria-hidden="true" /> {L.hero.watch}
            </a>
          </Reveal>
          <Reveal as="p" delay={300} className="mt-4 text-[13px] text-[#b3abdc]">
            {L.hero.note}
          </Reveal>
          <Reveal delay={340} className="mt-7">
            <StoreBadges light />
          </Reveal>
        </div>

        <Reveal delay={200} className="relative mx-auto w-full max-w-[330px] lg:max-w-[340px]">
          <div className="lp-float">
            <Phone src={shot("home", lang)} alt="onSave home screen" eager />
          </div>
          <div className="lp-float-slow absolute -left-16 top-[47%] hidden rounded-2xl bg-white px-4 py-3 text-os-deep shadow-xl sm:block">
            <p className="text-[11px] font-semibold uppercase tracking-wide text-[#6b6580]">{L.hero.chipSafe}</p>
            <p className="os-display text-[22px] font-extrabold text-[#0b7a55]">{L.hero.chipSafeAmount}</p>
          </div>
          <div className="lp-float absolute -right-10 top-[24%] hidden items-center gap-2.5 rounded-2xl bg-white px-3.5 py-3 text-os-deep shadow-xl sm:flex">
            <span className="flex h-9 w-9 items-center justify-center rounded-full bg-[#e3f4ec] text-[#0b7a55]">
              <HandCoins className="h-5 w-5" aria-hidden="true" />
            </span>
            <span>
              <span className="block text-[11px] font-semibold uppercase tracking-wide text-[#6b6580]">{L.hero.chipPot}</span>
              <span className="os-display block text-[18px] font-extrabold">{L.hero.chipPotAmount}</span>
            </span>
          </div>
          <div className="lp-float-slow absolute -left-8 bottom-10 hidden max-w-[230px] items-center gap-2.5 rounded-2xl bg-[#2a1f5c] px-3.5 py-3 text-white shadow-xl ring-1 ring-white/15 sm:flex">
            <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-os-mint/20 text-os-mint">
              <Sparkles className="h-5 w-5" aria-hidden="true" />
            </span>
            <span className="text-[13px] font-semibold leading-snug">{L.hero.chipPlan}</span>
          </div>
        </Reveal>
      </div>
    </section>
  );
}

function Trust() {
  const L = useL();
  const icons = [Landmark, ShieldCheck, Lock, MessageCircle];
  return (
    <section className="border-b border-os-line bg-os-card">
      <ul className="mx-auto grid max-w-6xl grid-cols-1 gap-x-6 gap-y-3 px-4 py-6 text-[14px] font-medium text-os-muted sm:grid-cols-2 sm:px-6 lg:grid-cols-4">
        {L.trust.map((text, i) => {
          const Icon = icons.at(i);
          return (
            <li key={text} className="flex items-center gap-2.5">
              <Icon className="h-4 w-4 shrink-0 text-os-brand" aria-hidden="true" /> {text}
            </li>
          );
        })}
      </ul>
    </section>
  );
}

const SLIDE_MS = 5000;

// The "clip": the app's own screens, playing like a short story.
function Clip() {
  const L = useL();
  const lang = useLang();
  const slides = L.clip.slides;
  const [i, setI] = useState(0);
  const [playing, setPlaying] = useState(true);
  const [visible, setVisible] = useState(false);
  const [reduced, setReduced] = useState(false);
  const box = useRef(null);
  useEffect(() => {
    setReduced(window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false);
    const el = box.current;
    if (!el || typeof IntersectionObserver === "undefined") return setVisible(true);
    const io = new IntersectionObserver(([e]) => setVisible(e.isIntersecting), { threshold: 0.35 });
    io.observe(el);
    return () => io.disconnect();
  }, []);
  const running = playing && visible && !reduced;
  useEffect(() => {
    if (!running) return;
    const id = setTimeout(() => setI((n) => (n + 1) % slides.length), SLIDE_MS);
    return () => clearTimeout(id);
  }, [running, i, slides.length]);

  return (
    <section id="how" className="scroll-mt-16 bg-os-bg py-20 lg:py-28">
      <div className="mx-auto max-w-6xl px-4 sm:px-6">
        <Reveal className="mx-auto max-w-2xl text-center">
          <p className="text-[13px] font-bold uppercase tracking-[0.14em] text-os-brand">{L.clip.eyebrow}</p>
          <h2 className="os-display mt-3 text-[34px] font-extrabold leading-tight tracking-tight sm:text-[44px]">{L.clip.title}</h2>
          <p className="mt-4 text-[17px] leading-relaxed text-os-muted">{L.clip.body}</p>
        </Reveal>

        <div ref={box} className="mt-14 grid items-center gap-12 lg:grid-cols-[1fr_380px_1fr]">
          <ol className="order-2 space-y-2 lg:order-1">
            {slides.slice(0, 3).map(([, title, text], k) => (
              <ClipStep key={title} n={k} active={i === k} title={title} text={text} onClick={() => setI(k)} running={running} />
            ))}
          </ol>
          <div className="order-1 mx-auto w-full max-w-[320px] lg:order-2">
            <div className="mb-3 flex gap-1.5" aria-hidden="true">
              {slides.map(([key], k) => (
                <span key={key} className="h-1 flex-1 overflow-hidden rounded-full bg-os-line">
                  <span
                    key={`${key}-${i}-${running}`}
                    className={cn("block h-full rounded-full bg-os-brand", k < i && "w-full", k > i && "w-0", k === i && (running ? "lp-progress" : "w-full"))}
                    style={k === i && running ? { animationDuration: `${SLIDE_MS}ms` } : undefined}
                  />
                </span>
              ))}
            </div>
            <div className="relative">
              <Phone src={shot(slides.at(0).at(0), lang)} alt="" className="invisible" />
              {slides.map(([key, title], k) => (
                <div key={key} className={cn("absolute inset-0 transition-all duration-700", k === i ? "scale-100 opacity-100" : "pointer-events-none scale-[0.97] opacity-0")} aria-hidden={k !== i}>
                  <Phone src={shot(key, lang)} alt={title} />
                </div>
              ))}
            </div>
            <div className="mt-4 flex items-center justify-center gap-3">
              <button
                type="button"
                onClick={() => setPlaying((p) => !p)}
                className="inline-flex h-10 items-center gap-2 rounded-full bg-os-card px-4 text-[13px] font-semibold text-os-ink ring-1 ring-os-line transition hover:ring-os-brand/40"
              >
                {running ? <Pause className="h-4 w-4" aria-hidden="true" /> : <Play className="h-4 w-4" aria-hidden="true" />}
                {running ? L.clip.pause : L.clip.play}
              </button>
              <span className="text-[13px] font-semibold text-os-muted" aria-live="polite">
                {i + 1} / {slides.length}
              </span>
            </div>
          </div>
          <ol className="order-3 space-y-2" start={4}>
            {slides.slice(3).map(([, title, text], k) => (
              <ClipStep key={title} n={k + 3} active={i === k + 3} title={title} text={text} onClick={() => setI(k + 3)} running={running} />
            ))}
          </ol>
        </div>
      </div>
    </section>
  );
}

function ClipStep({ n, active, title, text, onClick }) {
  return (
    <li>
      <button
        type="button"
        onClick={onClick}
        aria-current={active || undefined}
        className={cn("w-full rounded-2xl p-4 text-left transition", active ? "bg-os-card shadow-[0_10px_30px_-12px_rgba(36,26,79,0.25)] ring-1 ring-os-brand/30" : "hover:bg-os-card/60")}
      >
        <span className="flex items-start gap-3">
          <span className={cn("flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-[13px] font-bold", active ? "bg-os-btn text-white" : "bg-os-line-soft text-os-muted")}>{n + 1}</span>
          <span>
            <span className={cn("block text-[16px] font-bold", active ? "text-os-ink" : "text-os-ink/80")}>{title}</span>
            <span className={cn("mt-1 block text-[14px] leading-snug text-os-muted", !active && "line-clamp-2 lg:line-clamp-none")}>{text}</span>
          </span>
        </span>
      </button>
    </li>
  );
}

function CircleArt() {
  const people = [
    [150, 34, "GM", "#e9c9a8", "#5a3412"],
    [260, 110, "MN", "#8c76f0", "#ffffff"],
    [218, 240, "JK", "#f3b6cc", "#6e1e3d"],
    [82, 240, "AL", "#c9c1ee", "#241a4f"],
    [40, 110, "RB", "#e9c9a8", "#5a3412"],
  ];
  return (
    <svg viewBox="0 0 300 290" role="img" aria-label="A savings circle: five members around a shared pot" className="h-auto w-full max-w-[360px]">
      <circle cx="150" cy="150" r="118" fill="none" stroke="currentColor" strokeOpacity="0.18" strokeWidth="2" strokeDasharray="6 10" className="lp-spin-slow origin-center" style={{ transformBox: "fill-box" }} />
      <circle cx="150" cy="150" r="64" fill="#241a4f" />
      <circle cx="150" cy="150" r="46" fill="#3fc48e" />
      <text x="150" y="146" textAnchor="middle" fontFamily="Montserrat, sans-serif" fontWeight="800" fontSize="20" fill="#08402b">
        €1,200
      </text>
      <text x="150" y="164" textAnchor="middle" fontFamily="Inter, sans-serif" fontWeight="600" fontSize="10" fill="#08402b">
        POT
      </text>
      {people.map(([x, y, txt, bg, fg]) => (
        <g key={txt}>
          <line x1={x} y1={y} x2="150" y2="150" stroke="#3fc48e" strokeOpacity="0.35" strokeWidth="2" strokeDasharray="3 5" />
          <circle cx={x} cy={y} r="25" fill={bg} stroke="#ffffff" strokeWidth="3" />
          <text x={x} y={y + 5} textAnchor="middle" fontFamily="Inter, sans-serif" fontWeight="700" fontSize="13" fill={fg}>
            {txt}
          </text>
        </g>
      ))}
      <circle cx="218" cy="240" r="31" fill="none" stroke="#3fc48e" strokeWidth="3" />
    </svg>
  );
}

function Tontine() {
  const L = useL();
  const app = useAppLink("/onsave/new");
  return (
    <section id="likelemba" className="scroll-mt-16 bg-os-card py-20 lg:py-28">
      <div className="mx-auto grid max-w-6xl items-center gap-14 px-4 sm:px-6 lg:grid-cols-[0.9fr_1.1fr]">
        <Reveal className="text-os-ink">
          <p className="text-[13px] font-bold uppercase tracking-[0.14em] text-os-brand">{L.tontine.eyebrow}</p>
          <h2 className="os-display mt-3 text-[34px] font-extrabold leading-tight tracking-tight sm:text-[44px]">{L.tontine.title}</h2>
          <p className="mt-4 text-[17px] leading-relaxed text-os-muted">{L.tontine.body}</p>
          <div className="mt-8 flex justify-center text-os-ink lg:justify-start">
            <CircleArt />
          </div>
        </Reveal>
        <div>
          <ol className="relative space-y-4">
            <span className="absolute bottom-8 left-[27px] top-8 w-px bg-gradient-to-b from-os-brand/50 via-os-mint/50 to-transparent" aria-hidden="true" />
            {L.tontine.steps.map(([title, text], k) => (
              <Reveal as="li" key={title} delay={k * 90} className="relative flex gap-4 rounded-3xl bg-os-bg p-5 ring-1 ring-os-line">
                <span className="os-display relative z-10 flex h-[38px] w-[38px] shrink-0 items-center justify-center rounded-full bg-os-btn text-[16px] font-extrabold text-white shadow-[0_6px_16px_-6px_rgba(90,63,212,0.8)]">
                  {k + 1}
                </span>
                <span>
                  <span className="block text-[17px] font-bold">{title}</span>
                  <span className="mt-1 block text-[15px] leading-relaxed text-os-muted">{text}</span>
                </span>
              </Reveal>
            ))}
          </ol>
          <Reveal className="mt-5 flex flex-col gap-4 rounded-3xl bg-os-money-soft p-5 sm:flex-row sm:items-center sm:justify-between">
            <p className="text-[15px] font-semibold text-os-money">{L.tontine.example}</p>
            <Link to={app} className="inline-flex h-11 shrink-0 items-center justify-center gap-2 rounded-full bg-os-btn-money px-5 text-[14px] font-bold text-white">
              {L.tontine.cta} <ArrowRight className="h-4 w-4" aria-hidden="true" />
            </Link>
          </Reveal>
        </div>
      </div>
    </section>
  );
}

const FEATURE_ICONS = {
  fin: BarChart3,
  chat: MessageCircle,
  safe: ShieldCheck,
  budget: PieChart,
  debt: TrendingDown,
  lend: HandCoins,
  request: Send,
  collect: HeartHandshake,
  alerts: Bell,
};

function Features() {
  const L = useL();
  const lang = useLang();
  const items = L.features.items;
  const byKey = Object.fromEntries(items.map((x) => [x.at(0), x]));
  const small = items.filter(([k]) => k !== "fin" && k !== "chat");
  const Big = ({ k, img, tone }) => {
    const [, title, text] = byKey[k];
    const Icon = FEATURE_ICONS[k];
    return (
      <Reveal className={cn("group relative flex min-h-[420px] flex-col overflow-hidden rounded-[32px] p-7", tone)}>
        <span className="flex h-11 w-11 items-center justify-center rounded-2xl bg-white/15 text-white ring-1 ring-white/20">
          <Icon className="h-5 w-5" aria-hidden="true" />
        </span>
        <h3 className="os-display mt-5 text-[26px] font-extrabold text-white">{title}</h3>
        <p className="mt-2 max-w-sm text-[15px] leading-relaxed text-white/80">{text}</p>
        <div className="relative mt-6 flex flex-1 items-end justify-center">
          <div className="w-[62%] max-w-[250px] translate-y-16 transition duration-500 group-hover:translate-y-10">
            <Phone src={shot(img, lang)} alt={title} />
          </div>
        </div>
      </Reveal>
    );
  };
  return (
    <section id="features" className="scroll-mt-16 bg-os-bg py-20 lg:py-28">
      <div className="mx-auto max-w-6xl px-4 sm:px-6">
        <Reveal className="mx-auto max-w-2xl text-center">
          <p className="text-[13px] font-bold uppercase tracking-[0.14em] text-os-brand">{L.features.eyebrow}</p>
          <h2 className="os-display mt-3 text-[34px] font-extrabold leading-tight tracking-tight sm:text-[44px]">{L.features.title}</h2>
        </Reveal>
        <div className="mt-14 grid gap-5 md:grid-cols-2">
          <Big k="fin" img="fin" tone="bg-gradient-to-br from-[#5a3fd4] to-[#2a1f5c]" />
          <Big k="chat" img="chat" tone="bg-gradient-to-br from-[#0b7a55] to-[#08402b]" />
        </div>
        <div className="mt-5 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
          {small.map(([k, title, text], n) => {
            const Icon = FEATURE_ICONS[k];
            return (
              <Reveal key={k} delay={(n % 4) * 70} className={cn("rounded-[28px] bg-os-card p-6 ring-1 ring-os-line transition hover:-translate-y-0.5 hover:shadow-[0_18px_40px_-20px_rgba(36,26,79,0.35)]", n === small.length - 1 && small.length % 4 === 3 && "lg:col-span-2")}>
                <span className="flex h-11 w-11 items-center justify-center rounded-2xl bg-os-brand-soft text-os-brand">
                  <Icon className="h-5 w-5" aria-hidden="true" />
                </span>
                <h3 className="mt-4 text-[17px] font-bold">{title}</h3>
                <p className="mt-1.5 text-[14px] leading-relaxed text-os-muted">{text}</p>
              </Reveal>
            );
          })}
        </div>
      </div>
    </section>
  );
}

function Ask() {
  const L = useL();
  const lang = useLang();
  const app = useAppLink("/onsave/ask?fin=1");
  return (
    <section className="relative overflow-hidden bg-[#1a1240] py-20 text-white lg:py-28">
      <div className="pointer-events-none absolute -right-40 top-10 h-[480px] w-[480px] rounded-full bg-[#5a3fd4] opacity-40 blur-[120px]" aria-hidden="true" />
      <div className="relative mx-auto grid max-w-6xl items-center gap-14 px-4 sm:px-6 lg:grid-cols-2">
        <Reveal className="order-2 mx-auto w-full max-w-[320px] lg:order-1">
          <Phone src={shot("chat", lang)} alt={L.ask.title} />
        </Reveal>
        <Reveal className="order-1 lg:order-2">
          <p className="text-[13px] font-bold uppercase tracking-[0.14em] text-os-mint">{L.ask.eyebrow}</p>
          <h2 className="os-display mt-3 text-[34px] font-extrabold leading-tight tracking-tight sm:text-[44px]">{L.ask.title}</h2>
          <p className="mt-4 text-[17px] leading-relaxed text-[#d6d0f2]">{L.ask.body}</p>
          <ul className="mt-7 space-y-2.5">
            {L.ask.questions.map((q) => (
              <li key={q} className="flex w-fit max-w-full items-center gap-2.5 rounded-2xl rounded-bl-md bg-white/10 px-4 py-2.5 text-[15px] font-medium ring-1 ring-white/10">
                <MessageCircle className="h-4 w-4 shrink-0 text-os-mint" aria-hidden="true" /> {q}
              </li>
            ))}
          </ul>
          <Link to={app} className="mt-8 inline-flex h-13 items-center gap-2 rounded-full bg-white px-6 py-3.5 text-[15px] font-bold text-[#241a4f] transition hover:bg-os-mint">
            {L.ask.cta} <ArrowRight className="h-4 w-4" aria-hidden="true" />
          </Link>
          <p className="mt-3 text-[12.5px] text-[#b3abdc]">{L.ask.note}</p>
        </Reveal>
      </div>
    </section>
  );
}

function Roadmap() {
  const L = useL();
  const tones = [
    ["bg-os-money-soft text-os-money", "bg-os-money"],
    ["bg-os-brand-soft text-os-brand-ink", "bg-os-brand"],
    ["bg-os-line-soft text-os-muted", "bg-os-muted"],
  ];
  return (
    <section className="bg-os-card py-20 lg:py-28">
      <div className="mx-auto max-w-6xl px-4 sm:px-6">
        <Reveal className="max-w-2xl">
          <p className="text-[13px] font-bold uppercase tracking-[0.14em] text-os-brand">{L.roadmap.eyebrow}</p>
          <h2 className="os-display mt-3 text-[34px] font-extrabold leading-tight tracking-tight sm:text-[44px]">{L.roadmap.title}</h2>
          <p className="mt-4 text-[17px] leading-relaxed text-os-muted">{L.roadmap.body}</p>
        </Reveal>
        <div className="mt-12 grid gap-5 md:grid-cols-3">
          {L.roadmap.cols.map(([title, items], k) => {
            const [chip, dot] = tones.at(k);
            return (
              <Reveal key={title} delay={k * 100} className="rounded-[28px] bg-os-bg p-6 ring-1 ring-os-line">
                <span className={cn("inline-flex items-center gap-2 rounded-full px-3 py-1 text-[13px] font-bold", chip)}>
                  <span className={cn("h-2 w-2 rounded-full", dot, k === 0 && "lp-pulse")} aria-hidden="true" /> {title}
                </span>
                <ul className="mt-5 space-y-3">
                  {items.map((x) => (
                    <li key={x} className="flex gap-2.5 text-[15px] leading-snug">
                      {k === 0 ? <Check className="mt-0.5 h-4 w-4 shrink-0 text-os-money" aria-hidden="true" /> : <Gauge className="mt-0.5 h-4 w-4 shrink-0 text-os-muted" aria-hidden="true" />}
                      {x}
                    </li>
                  ))}
                </ul>
              </Reveal>
            );
          })}
        </div>
      </div>
    </section>
  );
}

function Pricing() {
  const L = useL();
  const app = useAppLink();
  const P = L.pricing;
  return (
    <section id="pricing" className="scroll-mt-16 bg-os-bg py-20 lg:py-28">
      <div className="mx-auto max-w-5xl px-4 sm:px-6">
        <Reveal className="mx-auto max-w-2xl text-center">
          <p className="text-[13px] font-bold uppercase tracking-[0.14em] text-os-brand">{P.eyebrow}</p>
          <h2 className="os-display mt-3 text-[34px] font-extrabold leading-tight tracking-tight sm:text-[44px]">{P.title}</h2>
        </Reveal>
        <div className="mt-12 grid gap-6 md:grid-cols-2">
          <Reveal className="flex flex-col rounded-[32px] bg-os-card p-8 ring-1 ring-os-line">
            <h3 className="text-[20px] font-bold">{P.free}</h3>
            <p className="mt-3 flex items-baseline gap-2">
              <span className="os-display text-[48px] font-extrabold leading-none">{P.freePrice}</span>
              <span className="text-[15px] text-os-muted">{P.freePer}</span>
            </p>
            <ul className="mt-7 flex-1 space-y-3">
              {P.freeItems.map((x) => (
                <li key={x} className="flex gap-2.5 text-[15px]">
                  <Check className="mt-0.5 h-5 w-5 shrink-0 text-os-money" aria-hidden="true" /> {x}
                </li>
              ))}
            </ul>
            <Link to={app} className="mt-8 flex h-13 items-center justify-center rounded-full py-3.5 text-[15px] font-bold text-os-ink ring-1 ring-os-line transition hover:bg-os-line-soft">
              {P.freeCta}
            </Link>
          </Reveal>
          <Reveal delay={100} className="relative flex flex-col overflow-hidden rounded-[32px] bg-gradient-to-br from-[#5a3fd4] to-[#241a4f] p-8 text-white shadow-[0_30px_60px_-25px_rgba(90,63,212,0.7)]">
            <span className="absolute right-6 top-6 rounded-full bg-os-mint px-3 py-1 text-[12px] font-bold text-[#08402b]">{P.popular}</span>
            <h3 className="text-[20px] font-bold">{P.pro}</h3>
            <p className="mt-3 flex items-baseline gap-2">
              <span className="os-display text-[48px] font-extrabold leading-none">{P.proPrice}</span>
              <span className="text-[15px] text-white/70">{P.proPer}</span>
            </p>
            <ul className="mt-7 flex-1 space-y-3">
              {P.proItems.map((x) => (
                <li key={x} className="flex gap-2.5 text-[15px]">
                  <Check className="mt-0.5 h-5 w-5 shrink-0 text-os-mint" aria-hidden="true" /> {x}
                </li>
              ))}
            </ul>
            <Link to={app} className="mt-8 flex h-13 items-center justify-center rounded-full bg-white py-3.5 text-[15px] font-bold text-[#241a4f] transition hover:bg-os-mint">
              {P.proCta}
            </Link>
          </Reveal>
        </div>
        <p className="mt-5 text-center text-[13px] text-os-muted">{P.note}</p>
      </div>
    </section>
  );
}

function Faq() {
  const L = useL();
  return (
    <section id="faq" className="scroll-mt-16 bg-os-card py-20 lg:py-28">
      <div className="mx-auto max-w-3xl px-4 sm:px-6">
        <Reveal className="text-center">
          <p className="text-[13px] font-bold uppercase tracking-[0.14em] text-os-brand">{L.faq.eyebrow}</p>
          <h2 className="os-display mt-3 text-[34px] font-extrabold leading-tight tracking-tight sm:text-[44px]">{L.faq.title}</h2>
        </Reveal>
        <div className="mt-10 divide-y divide-os-line rounded-[28px] bg-os-bg px-6 ring-1 ring-os-line">
          {L.faq.items.map(([q, a]) => (
            <details key={q} className="group py-5">
              <summary className="flex cursor-pointer list-none items-center justify-between gap-4 text-[17px] font-bold [&::-webkit-details-marker]:hidden">
                {q}
                <ChevronDown className="h-5 w-5 shrink-0 text-os-muted transition group-open:rotate-180" aria-hidden="true" />
              </summary>
              <p className="mt-3 text-[15px] leading-relaxed text-os-muted">{a}</p>
            </details>
          ))}
        </div>
      </div>
    </section>
  );
}

function FinalCta() {
  const L = useL();
  const { isSignedIn } = useAuth();
  const app = useAppLink();
  return (
    <section className="bg-os-bg px-4 py-20 sm:px-6">
      <Reveal className="relative mx-auto max-w-6xl overflow-hidden rounded-[40px] bg-[#1a1240] px-6 py-16 text-center text-white sm:px-12">
        <div className="pointer-events-none absolute -left-24 -top-24 h-80 w-80 rounded-full bg-[#5a3fd4] opacity-50 blur-[100px]" aria-hidden="true" />
        <div className="pointer-events-none absolute -bottom-24 -right-16 h-80 w-80 rounded-full bg-[#3fc48e] opacity-30 blur-[100px]" aria-hidden="true" />
        <div className="relative">
          <h2 className="os-display text-[34px] font-extrabold leading-tight tracking-tight sm:text-[48px]">{L.final.title}</h2>
          <p className="mx-auto mt-4 max-w-xl text-[17px] leading-relaxed text-[#d6d0f2]">{L.final.body}</p>
          <div className="mt-8 flex flex-col items-center justify-center gap-3 sm:flex-row">
            <Link to={app} className="inline-flex h-14 items-center gap-2 rounded-full bg-os-mint px-7 text-[16px] font-bold text-[#08402b] transition hover:brightness-105">
              {isSignedIn ? L.nav.open : L.hero.cta} <ArrowRight className="h-5 w-5" aria-hidden="true" />
            </Link>
          </div>
          <StoreBadges light className="mt-6 justify-center" />
          <p className="mt-3 text-[13px] text-[#b3abdc]">{L.store.web}</p>
        </div>
      </Reveal>
    </section>
  );
}

function Footer() {
  const L = useL();
  const F = L.footer;
  const col = "text-[14px] text-os-muted transition hover:text-os-ink";
  return (
    <footer className="border-t border-os-line bg-os-card">
      <div className="mx-auto grid max-w-6xl gap-10 px-4 py-14 sm:px-6 md:grid-cols-[1.4fr_1fr_1fr_1fr]">
        <div>
          <Logo />
          <p className="mt-3 max-w-xs text-[14px] leading-relaxed text-os-muted">{F.tagline}</p>
          <div className="mt-5">
            <Lang />
          </div>
        </div>
        <div>
          <p className="text-[13px] font-bold uppercase tracking-wide">{F.product}</p>
          <ul className="mt-4 space-y-2.5">
            <li>
              <Link to="/onsave" className={col}>
                {F.links.onsave}
              </Link>
            </li>
            <li>
              <a href="#features" className={col}>
                {F.links.fin}
              </a>
            </li>
            <li>
              <Link to="/onsave/ask" className={col}>
                {F.links.chat}
              </Link>
            </li>
            <li>
              <a href="#pricing" className={col}>
                {F.links.pricing}
              </a>
            </li>
          </ul>
        </div>
        <div>
          <p className="text-[13px] font-bold uppercase tracking-wide">{F.app}</p>
          <ul className="mt-4 space-y-2.5">
            <li>
              <Link to="/onsave" className={col}>
                {F.links.web}
              </Link>
            </li>
            <li className="text-[14px] text-os-muted">{F.links.iphone}</li>
            <li className="text-[14px] text-os-muted">{F.links.android}</li>
          </ul>
        </div>
        <div>
          <p className="text-[13px] font-bold uppercase tracking-wide">{F.legal}</p>
          <ul className="mt-4 space-y-2.5">
            <li>
              <Link to="/privacy" className={col}>
                {F.links.privacy}
              </Link>
            </li>
            <li>
              <Link to="/terms" className={col}>
                {F.links.terms}
              </Link>
            </li>
            <li>
              <a href="mailto:hello@mayelai.com" className={col}>
                hello@mayelai.com
              </a>
            </li>
          </ul>
        </div>
      </div>
      <div className="border-t border-os-line">
        <div className="mx-auto flex max-w-6xl flex-col gap-2 px-4 py-6 text-[12.5px] leading-relaxed text-os-muted sm:px-6 md:flex-row md:justify-between">
          <p>© {new Date().getFullYear()} Mayel&apos;AI</p>
          <p className="max-w-3xl md:text-right">{F.fine}</p>
        </div>
      </div>
    </footer>
  );
}

export default function LandingPage() {
  const lang = useLang();
  useEffect(() => {
    const prev = document.title;
    document.title = lang === "fr" ? "Mayel'AI · onSave : tontines, argent en famille et AI Fin" : "Mayel'AI · onSave: savings circles, family money and AI Fin";
    document.documentElement.lang = lang;
    return () => {
      document.title = prev;
    };
  }, [lang]);
  return (
    <div className="onsave min-h-dvh bg-os-bg text-os-ink antialiased">
      <Nav />
      <main>
        <Hero />
        <Trust />
        <Clip />
        <Tontine />
        <Features />
        <Ask />
        <Roadmap />
        <Pricing />
        <Faq />
        <FinalCta />
      </main>
      <Footer />
    </div>
  );
}
