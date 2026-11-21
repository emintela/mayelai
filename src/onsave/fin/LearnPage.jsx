import { useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { ArrowUp, Banknote, BarChart3, Calculator, CreditCard, Globe2, Home, PiggyBank, Receipt, Send, TrendingDown, Wallet } from "lucide-react";
import { useLang, useT } from "@/lib/i18n";
import { cn } from "@/lib/utils";
import { card } from "../ui";
import { ToolHeader, askLink } from "./ToolPages";

// Financial education: topics explained simply, in the language people choose.

const LANGS = ["English", "Français", "Lingala", "Kiswahili", "Tshiluba", "Kikongo"];

const TOPICS = [
  ["credit", CreditCard, "#2f7de1"],
  ["debt", TrendingDown, "#d64545"],
  ["401k", PiggyBank, "#1f9d61"],
  ["ira", Wallet, "#a64fd9"],
  ["etf", BarChart3, "#5a3fd4"],
  ["taxes", Receipt, "#e0852b"],
  ["mortgage", Home, "#1b9aaa"],
  ["crossborder", Globe2, "#c2489b"],
  ["budget", Calculator, "#4f7a8a"],
  ["remit", Send, "#0b7a55"],
];

export default function LearnPage() {
  const t = useT();
  const ui = useLang();
  const navigate = useNavigate();
  const [lang, setLang] = useState(ui === "fr" ? "Français" : "English");
  const [q, setQ] = useState("");
  const own = (e) => {
    e.preventDefault();
    const text = q.trim();
    if (text) navigate(askLink(lang === (ui === "fr" ? "Français" : "English") ? text : `${text}\n\n(Answer in ${lang}.)`));
  };

  return (
    <div className="space-y-4 pt-2">
      <ToolHeader tool="/onsave/learn" title={t("lrnTitle")} body={t("lrnBody")} />

      <section>
        <p className="mb-2 text-[13px] font-semibold text-os-muted">{t("lrnLang")}</p>
        <div className="-mx-5 flex gap-2 overflow-x-auto px-5 pb-1">
          {LANGS.map((l) => (
            <button
              key={l}
              type="button"
              onClick={() => setLang(l)}
              aria-pressed={lang === l}
              className={cn(
                "h-9 shrink-0 rounded-full border px-4 text-[13px] font-semibold transition",
                lang === l ? "border-os-brand bg-os-btn text-white" : "border-os-line bg-os-card text-os-ink"
              )}
            >
              {l}
            </button>
          ))}
        </div>
      </section>

      <section>
        <h2 className="mb-2 text-[15px] font-bold">{t("lrnTopics")}</h2>
        <div className="grid grid-cols-2 gap-2.5">
          {TOPICS.map(([k, Icon, color]) => (
            <Link
              key={k}
              to={askLink(t("lrnAsk", { topic: t(`lrn_${k}`), lang }))}
              className={cn(card, "flex flex-col gap-1.5 rounded-2xl p-3 transition hover:border-os-brand/40 active:scale-[0.98]")}
            >
              <span className="flex h-9 w-9 items-center justify-center rounded-xl" style={{ background: `${color}1f`, color }}>
                <Icon className="h-5 w-5" aria-hidden="true" />
              </span>
              <span className="text-[14px] font-bold leading-snug">{t(`lrn_${k}`)}</span>
              <span className="-mt-0.5 text-[12px] leading-snug text-os-muted">{t(`lrn_${k}Body`)}</span>
            </Link>
          ))}
        </div>
      </section>

      <form onSubmit={own} className={cn(card, "p-4")}>
        <label htmlFor="learn-q" className="flex items-center gap-2 text-[14px] font-bold">
          <Banknote className="h-4 w-4 text-os-brand" aria-hidden="true" /> {t("lrnOwn")}
        </label>
        <div className="mt-2 flex items-center gap-2">
          <input
            id="learn-q"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder={t("lrnOwnPh")}
            className="h-11 min-w-0 flex-1 rounded-full border border-os-line bg-os-bg px-4 text-base outline-none focus:border-os-brand"
          />
          <button type="submit" disabled={!q.trim()} aria-label={t("lrnGo")} className="flex h-11 w-11 shrink-0 items-center justify-center rounded-full bg-os-btn text-white disabled:opacity-40">
            <ArrowUp className="h-5 w-5" />
          </button>
        </div>
      </form>

      <p className="px-2 text-center text-[11.5px] text-os-muted">{t("lrnNote")}</p>
    </div>
  );
}
