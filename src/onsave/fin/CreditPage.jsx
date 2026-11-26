import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { Check, ChevronDown, Loader2, ShieldAlert, Sparkles, Trash2 } from "lucide-react";
import { useApi } from "@/lib/api";
import { useLang, useT } from "@/lib/i18n";
import { todayISO } from "@/lib/money";
import { cn } from "@/lib/utils";
import { btnBrand, card } from "../ui";
import { Donut } from "./MonthCard";
import { ToolHeader, askLink } from "./ToolPages";

// Newcomer credit builder: the steps to a US credit score from zero, in
// order. People tick steps off; the bank fills in what it can see.

const STEPS = {
  id: {
    en: ["Get an SSN or ITIN", "Lenders and credit bureaus need a number to start your credit file.", [
      "If you're allowed to work, apply for a Social Security number at a Social Security office.",
      "If you can't get an SSN, apply for an ITIN with IRS Form W-7, usually with your tax return.",
      "Some banks and secured cards accept an ITIN. Ask before you apply.",
    ], "I'm new to the US. How do I get an SSN or an ITIN, and which one can I get?"],
    fr: ["Obtenir un SSN ou un ITIN", "Les prêteurs et les agences de crédit ont besoin d'un numéro pour ouvrir votre dossier de crédit.", [
      "Si vous avez le droit de travailler, demandez un numéro de Sécurité sociale (SSN) dans un bureau de la Social Security.",
      "Si vous ne pouvez pas avoir de SSN, demandez un ITIN avec le formulaire IRS W-7, souvent avec votre déclaration d'impôts.",
      "Certaines banques et cartes sécurisées acceptent l'ITIN. Demandez avant de postuler.",
    ], "Je suis nouveau aux États-Unis. Comment obtenir un SSN ou un ITIN, et lequel puis-je avoir ?"],
  },
  bank: {
    en: ["Open a US bank account", "A checking account shows steady money and lets you pay bills and a card automatically.", [
      "Open a checking and a savings account; credit unions often have low fees.",
      "Connect it to Mayel'AI and this step is checked for you.",
    ], "Which kind of US bank account should I open as a newcomer, and how do I avoid fees?"],
    fr: ["Ouvrir un compte bancaire américain", "Un compte courant montre des revenus réguliers et permet de payer factures et carte automatiquement.", [
      "Ouvrez un compte courant et un compte d'épargne ; les credit unions ont souvent des frais bas.",
      "Connectez-le à Mayel'AI et cette étape est cochée pour vous.",
    ], "Quel compte bancaire ouvrir quand on arrive aux États-Unis, et comment éviter les frais ?"],
  },
  card: {
    en: ["Get a secured card or credit-builder loan", "This is the account that creates your credit history.", [
      "With a secured card, a deposit of about $200 to $500 becomes your limit.",
      "Pick one with no annual fee that reports to all three bureaus: Equifax, Experian and TransUnion.",
      "Credit unions also offer credit-builder loans: you repay a small loan and get the money at the end.",
    ], "Help me choose between a secured credit card and a credit-builder loan. What should I look for?"],
    fr: ["Prendre une carte sécurisée ou un prêt « credit-builder »", "C'est ce compte qui crée votre historique de crédit.", [
      "Avec une carte sécurisée, un dépôt d'environ 200 à 500 $ devient votre plafond.",
      "Choisissez-en une sans frais annuels qui déclare aux trois agences : Equifax, Experian et TransUnion.",
      "Les credit unions proposent aussi des prêts « credit-builder » : vous remboursez un petit prêt et recevez l'argent à la fin.",
    ], "Aide-moi à choisir entre une carte de crédit sécurisée et un prêt « credit-builder ». Que regarder ?"],
  },
  use: {
    en: ["Use a little, pay in full", "How much of your limit you use is about 30% of your score.", [
      "Put one small bill, like your phone, on the card.",
      "Keep the balance under 30% of the limit, under 10% if you can.",
      "Pay the full statement balance every month so you pay no interest.",
    ], "How should I use my first credit card to build my score without paying interest?"],
    fr: ["Utiliser peu, rembourser tout", "La part de votre plafond utilisée compte pour environ 30 % du score.", [
      "Mettez une petite facture, comme le téléphone, sur la carte.",
      "Gardez le solde sous 30 % du plafond, sous 10 % si possible.",
      "Payez tout le solde du relevé chaque mois pour ne pas payer d'intérêts.",
    ], "Comment utiliser ma première carte de crédit pour bâtir mon score sans payer d'intérêts ?"],
  },
  autopay: {
    en: ["Turn on autopay", "Paying on time is the biggest part of your score, about 35%.", [
      "Set autopay for at least the minimum payment, then pay the rest yourself.",
      "A payment 30 or more days late can hurt your score for years.",
    ], "How do I set up autopay so I never miss a credit card or loan payment?"],
    fr: ["Activer le paiement automatique", "Payer à temps est la plus grande part du score, environ 35 %.", [
      "Activez le paiement automatique d'au moins le minimum, puis payez le reste vous-même.",
      "Un retard de 30 jours ou plus peut nuire à votre score pendant des années.",
    ], "Comment activer le paiement automatique pour ne jamais rater un paiement de carte ou de prêt ?"],
  },
  rent: {
    en: ["Get credit for rent and bills", "Rent you already pay can count toward your credit.", [
      "Ask your landlord if they report rent payments to the credit bureaus.",
      "Rent-reporting services can report it for you; check the fee first.",
      "Some bureaus let you add phone, utility and streaming payments for free.",
    ], "How can I get my rent and bill payments reported to build my credit, and what does it cost?"],
    fr: ["Faire compter loyer et factures", "Le loyer que vous payez déjà peut compter pour votre crédit.", [
      "Demandez à votre propriétaire s'il déclare les loyers aux agences de crédit.",
      "Des services de déclaration de loyer peuvent le faire ; vérifiez d'abord les frais.",
      "Certaines agences permettent d'ajouter gratuitement téléphone, électricité et abonnements.",
    ], "Comment faire déclarer mes loyers et factures pour bâtir mon crédit, et combien ça coûte ?"],
  },
  report: {
    en: ["Check your credit reports", "Mistakes and fraud on your report lower your score.", [
      "Get your reports free at annualcreditreport.com, the official site.",
      "Dispute anything that isn't yours with the bureau that shows it.",
      "A credit freeze is free and stops anyone opening accounts in your name.",
    ], "How do I read my credit report, dispute a mistake, and freeze my credit?"],
    fr: ["Vérifier vos rapports de crédit", "Les erreurs et fraudes sur votre rapport font baisser votre score.", [
      "Obtenez vos rapports gratuitement sur annualcreditreport.com, le site officiel.",
      "Contestez tout ce qui n'est pas à vous auprès de l'agence concernée.",
      "Le gel du crédit est gratuit et empêche quiconque d'ouvrir un compte à votre nom.",
    ], "Comment lire mon rapport de crédit, contester une erreur et geler mon crédit ?"],
  },
  grow: {
    en: ["Grow it after 6 to 12 months", "With a year of on-time payments, you can get better cards and loans.", [
      "Ask to turn your secured card into a regular card and get your deposit back.",
      "Ask for a higher limit, which lowers how much of it you use.",
      "Keep your oldest card open, and don't apply for many cards at once.",
    ], "I've had my secured card for a while. What should I do next to grow my credit score?"],
    fr: ["Progresser après 6 à 12 mois", "Après un an de paiements à temps, vous pouvez obtenir de meilleures cartes et prêts.", [
      "Demandez à transformer la carte sécurisée en carte normale et à récupérer votre dépôt.",
      "Demandez un plafond plus élevé, ce qui baisse la part utilisée.",
      "Gardez votre plus ancienne carte ouverte et ne demandez pas plusieurs cartes à la fois.",
    ], "J'ai ma carte sécurisée depuis un moment. Que faire ensuite pour faire monter mon score ?"],
  },
};
const ORDER = ["id", "bank", "card", "use", "autopay", "rent", "report", "grow"];

const band = (s) => (s >= 800 ? "exc" : s >= 740 ? "vgood" : s >= 670 ? "good" : s >= 580 ? "fair" : "poor");
const bandColor = { poor: "#d64545", fair: "#e0852b", good: "#2f7de1", vgood: "#1f9d61", exc: "#0b8a5a" };
const shortDate = (iso, lang) => {
  const [y, m, d] = iso.split("-").map(Number);
  return new Date(y, m - 1, d).toLocaleDateString(lang, { month: "short", day: "numeric", year: "numeric" });
};

// The score over time: a small line from the scores they entered.
function Sparkline({ scores }) {
  if (scores.length < 2) return null;
  const w = 120, h = 36;
  const vals = scores.map((s) => s.score);
  const lo = Math.min(...vals) - 10, hi = Math.max(...vals) + 10;
  const pts = vals.map((v, i) => [(i / (vals.length - 1)) * w, h - ((v - lo) / (hi - lo)) * h]);
  const last = pts[pts.length - 1];
  return (
    <svg width={w} height={h + 4} viewBox={`0 -2 ${w} ${h + 4}`} aria-hidden="true" className="shrink-0 overflow-visible">
      <polyline points={pts.map((p) => p.join(",")).join(" ")} fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinejoin="round" strokeLinecap="round" />
      <circle cx={last[0]} cy={last[1]} r="3.5" fill="currentColor" />
    </svg>
  );
}

function ScoreCard({ v, onAdd, onRemove }) {
  const t = useT();
  const lang = useLang();
  const [adding, setAdding] = useState(false);
  const [score, setScore] = useState("");
  const [on, setOn] = useState(todayISO());
  const [busy, setBusy] = useState(false);
  const last = v.scores[v.scores.length - 1];
  const first = v.scores[0];
  const done = v.done.length + (v.has_bank && !v.done.includes("bank") ? 1 : 0);
  const n = Number(score);
  const save = async (e) => {
    e.preventDefault();
    setBusy(true);
    try {
      await onAdd(n, on);
      setAdding(false);
      setScore("");
    } finally {
      setBusy(false);
    }
  };
  return (
    <section className={cn(card, "p-4")}>
      <div className="flex items-center gap-4">
        <Donut parts={done > 0 ? [{ category: "done", cents: done, color: "#1f9d61" }] : []} total={ORDER.length} size={84} stroke={10}>
          <span className="os-display text-[18px] font-extrabold">{done}/{ORDER.length}</span>
        </Donut>
        <div className="min-w-0 flex-1">
          <p className="text-[13px] text-os-muted">{t("crProgress", { done, total: ORDER.length })}</p>
          <p className="mt-1 text-[14px] font-bold">{t("crScore")}</p>
          {last ? (
            <div className="flex items-end justify-between gap-2" style={{ color: bandColor[band(last.score)] }}>
              <p>
                <span className="os-display text-[30px] font-extrabold leading-none">{last.score}</span>{" "}
                <span className="text-[13px] font-bold">{t(`crBand_${band(last.score)}`)}</span>
              </p>
              <Sparkline scores={v.scores} />
            </div>
          ) : (
            <p className="text-[13px] text-os-muted">{t("crNoScore")}</p>
          )}
          {last && first !== last && (
            <p className="text-[12px] text-os-muted">
              {t("crSince", { diff: `${last.score - first.score >= 0 ? "+" : ""}${last.score - first.score}`, date: shortDate(first.on, lang) })}
            </p>
          )}
        </div>
      </div>
      {adding ? (
        <form onSubmit={save} className="mt-3 border-t border-os-line pt-3">
          <p className="text-[14px] font-bold">{t("crAddTitle")}</p>
          <div className="mt-2 grid grid-cols-2 gap-2">
            <label className="text-[12px] text-os-muted">
              {t("crScoreLabel")}
              <input
                id="credit-score"
                inputMode="numeric"
                autoFocus
                value={score}
                onChange={(e) => setScore(e.target.value.replace(/\D/g, "").slice(0, 3))}
                placeholder="650"
                className="mt-1 h-11 w-full rounded-full border border-os-line bg-os-bg px-4 text-base text-os-ink outline-none focus:border-os-brand"
              />
            </label>
            <label className="text-[12px] text-os-muted">
              {t("crDateLabel")}
              <input
                id="credit-date"
                type="date"
                max={todayISO()}
                value={on}
                onChange={(e) => setOn(e.target.value)}
                className="mt-1 h-11 w-full rounded-full border border-os-line bg-os-bg px-3 text-base text-os-ink outline-none focus:border-os-brand"
              />
            </label>
          </div>
          <div className="mt-2 flex items-center gap-3">
            <button type="submit" disabled={busy || n < 300 || n > 850 || !on} className={cn(btnBrand, "h-10 px-5")}>
              {busy ? <Loader2 className="h-4 w-4 animate-spin" /> : t("crSave")}
            </button>
            <button type="button" onClick={() => setAdding(false)} className="text-[13px] font-semibold text-os-muted">
              {t("crCancel")}
            </button>
          </div>
        </form>
      ) : (
        <button type="button" onClick={() => setAdding(true)} className="mt-3 h-10 w-full rounded-full border border-os-brand/25 bg-os-brand-soft text-[14px] font-semibold text-os-brand-ink">
          {t("crAdd")}
        </button>
      )}
      <p className="mt-2 text-[11.5px] text-os-muted">{t("crScoreWhere")}</p>
      {v.scores.length > 0 && (
        <ul className="mt-2 divide-y divide-os-line border-t border-os-line">
          {[...v.scores].reverse().slice(0, 4).map((s) => (
            <li key={s.id} className="flex items-center justify-between py-1.5 text-[13px]">
              <span className="text-os-muted">{shortDate(s.on, lang)}</span>
              <span className="flex items-center gap-2">
                <span className="font-bold tabular-nums">{s.score}</span>
                <button type="button" onClick={() => onRemove(s.id)} aria-label={t("crRemove")} className="flex h-8 w-8 items-center justify-center rounded-full text-os-muted hover:bg-os-line-soft">
                  <Trash2 className="h-3.5 w-3.5" />
                </button>
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function Step({ k, n, v, done, auto, onToggle }) {
  const t = useT();
  const lang = useLang() === "fr" ? "fr" : "en";
  const [open, setOpen] = useState(false);
  const [title, why, how, ask] = STEPS[k][lang];
  const isDone = done || auto;
  const pct = v.utilization != null ? Math.round(v.utilization) : null;
  return (
    <li className={cn(card, "p-3.5", isDone && "border-[#1f9d61]/30")}>
      <div className="flex items-start gap-3">
        <span
          className={cn(
            "flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-[14px] font-extrabold",
            isDone ? "bg-[#1f9d61] text-white" : "bg-os-line-soft text-os-muted"
          )}
        >
          {isDone ? <Check className="h-4 w-4" /> : n}
        </span>
        <div className="min-w-0 flex-1">
          <p className={cn("text-[15px] font-bold leading-snug", isDone && "text-os-muted line-through decoration-os-muted/50")}>{title}</p>
          <p className="mt-0.5 text-[13px] leading-snug text-os-muted">{why}</p>
          {k === "card" && v.cards.length > 0 && <p className="mt-1 text-[12.5px] font-semibold text-[#1f9d61]">{t("crCards", { names: v.cards.map((c) => c.name).join(", ") })}</p>}
          {k === "use" && pct != null && (
            <p className={cn("mt-1 text-[12.5px] font-semibold", pct < 30 ? "text-[#1f9d61]" : "text-os-warn")}>
              {t("crUse", { pct })} {pct < 30 ? t("crUseGood") : t("crUseHigh")}
            </p>
          )}
          <button type="button" onClick={() => setOpen((x) => !x)} aria-expanded={open} className="mt-1.5 inline-flex items-center gap-1 text-[13px] font-semibold text-os-brand">
            {t("crHow")} <ChevronDown className={cn("h-4 w-4 transition", open && "rotate-180")} />
          </button>
          {open && (
            <ul className="mt-1.5 list-disc space-y-1 pl-4 text-[13px] leading-snug">
              {how.map((x) => (
                <li key={x}>{x}</li>
              ))}
            </ul>
          )}
          <div className="mt-2.5 flex flex-wrap items-center gap-2">
            {auto && !done ? (
              <span className="text-[12.5px] font-semibold text-[#1f9d61]">{t("crAuto")}</span>
            ) : (
              <button
                type="button"
                onClick={() => onToggle(k, !done)}
                aria-pressed={done}
                className={cn(
                  "inline-flex h-9 items-center gap-1.5 rounded-full px-3.5 text-[13px] font-semibold",
                  done ? "bg-[#1f9d611f] text-[#1f9d61]" : "border border-os-line bg-os-card text-os-ink"
                )}
              >
                <Check className="h-4 w-4" /> {done ? t("crDone") : t("crMark")}
              </button>
            )}
            <Link to={askLink(ask, true)} className="inline-flex h-9 items-center gap-1.5 rounded-full px-3 text-[13px] font-semibold text-os-brand hover:bg-os-brand-soft">
              <Sparkles className="h-4 w-4" /> {t("crAsk")}
            </Link>
          </div>
        </div>
      </div>
    </li>
  );
}

export default function CreditPage() {
  const t = useT();
  const api = useApi();
  const [v, setV] = useState(null);
  useEffect(() => {
    api
      .finCredit()
      .then(setV)
      .catch(() => setV({ done: [], scores: [], cards: [], has_bank: false, utilization: null }));
  }, [api]);
  const toggle = async (step, done) => {
    setV((x) => ({ ...x, done: done ? [...x.done, step] : x.done.filter((s) => s !== step) }));
    try {
      await api.finCreditStep(step, done);
    } catch {
      setV((x) => ({ ...x, done: done ? x.done.filter((s) => s !== step) : [...x.done, step] }));
    }
  };
  const addScore = async (score, on) => {
    const s = await api.finCreditScore(score, on, todayISO());
    setV((x) => ({ ...x, scores: [...x.scores, s].sort((a, b) => a.on.localeCompare(b.on)) }));
  };
  const removeScore = async (id) => {
    await api.finCreditScoreDelete(id);
    setV((x) => ({ ...x, scores: x.scores.filter((s) => s.id !== id) }));
  };

  return (
    <div className="space-y-4 pt-2">
      <ToolHeader tool="/onsave/credit" title={t("crTitle")} body={t("crBody")} />
      {!v ? (
        <p className="flex justify-center py-6 text-os-muted">
          <Loader2 className="h-5 w-5 animate-spin" />
        </p>
      ) : (
        <>
          <ScoreCard v={v} onAdd={addScore} onRemove={removeScore} />
          <ol className="space-y-2.5">
            {ORDER.map((k, i) => (
              <Step key={k} k={k} n={i + 1} v={v} done={v.done.includes(k)} auto={k === "bank" && v.has_bank} onToggle={toggle} />
            ))}
          </ol>
        </>
      )}
      <Link to="/onsave/scams" className="flex items-start gap-3 rounded-2xl border border-os-warn/25 bg-os-warn-soft p-3.5">
        <ShieldAlert className="mt-0.5 h-5 w-5 shrink-0 text-os-warn" aria-hidden="true" />
        <span>
          <span className="block text-[14px] font-bold">{t("crScamTitle")}</span>
          <span className="block text-[12.5px] leading-snug text-os-muted">{t("crScamBody")}</span>
        </span>
      </Link>
    </div>
  );
}
