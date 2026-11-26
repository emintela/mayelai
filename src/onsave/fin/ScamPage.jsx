import { useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import {
  AlertTriangle,
  ArrowUp,
  Bitcoin,
  ChevronDown,
  ExternalLink,
  FileWarning,
  Gift,
  Hammer,
  HeartCrack,
  Home,
  Landmark,
  Loader2,
  MessageCircleWarning,
  Phone,
  ShieldCheck,
  Sparkles,
  Users,
  Wallet,
} from "lucide-react";
import { useApi } from "@/lib/api";
import { useLang, useT } from "@/lib/i18n";
import { todayISO } from "@/lib/money";
import { cn } from "@/lib/utils";
import { card, money } from "../ui";
import { ToolHeader, askLink } from "./ToolPages";

// Scam alerts: payments in the ways scammers ask to be paid, a "is this a
// scam?" check with Mayele, the scams that target immigrant communities, real
// cases, and where to report.

const FLAGS = {
  en: [
    "Guaranteed or very high returns, like 10% a week",
    "Bonuses for bringing in friends, family or church members",
    "Pressure to act now, and to keep it secret",
    "Payment by crypto, gift cards, wire or cash pickup",
    "A \"government officer\" who calls and asks for money",
    "Immigration help from someone who isn't a lawyer or accredited representative",
  ],
  fr: [
    "Des gains garantis ou très élevés, comme 10 % par semaine",
    "Des bonus pour faire venir amis, famille ou membres de l'église",
    "La pression pour agir vite, et garder le secret",
    "Un paiement en crypto, cartes cadeaux, virement ou retrait d'espèces",
    "Un « agent du gouvernement » qui appelle et demande de l'argent",
    "Une aide à l'immigration par quelqu'un qui n'est ni avocat ni représentant agréé",
  ],
};

// [icon, color, en: [title, how, signs, do, ask], fr: …]
const TYPES = [
  [Bitcoin, "#e0852b", {
    en: ["Crypto and trading \"clubs\"", "Someone in your church, WhatsApp group or community invites you to a crypto or forex platform with big weekly returns. Early members get paid with the money of new members.", "Returns that never go down; bonuses for recruiting; you can't withdraw, or must pay a \"fee\" to withdraw.", "Don't send more money. Try to withdraw, keep every message, and report it to the FBI at ic3.gov.", "Someone invited me to a crypto or trading investment club. How do I know if it's a Ponzi scheme?"],
    fr: ["« Clubs » de crypto et de trading", "Quelqu'un de votre église, groupe WhatsApp ou communauté vous invite sur une plateforme crypto ou forex avec de gros gains chaque semaine. Les premiers membres sont payés avec l'argent des nouveaux.", "Des gains qui ne baissent jamais ; des bonus pour recruter ; impossible de retirer, ou des « frais » à payer pour retirer.", "N'envoyez plus d'argent. Essayez de retirer, gardez tous les messages et signalez au FBI sur ic3.gov.", "On m'a invité dans un club d'investissement crypto ou trading. Comment savoir si c'est une pyramide de Ponzi ?"],
  }],
  [Phone, "#2f7de1", {
    en: ["Fake government calls", "A caller says they're from immigration, the IRS, the police or a court. You owe a fine or will be arrested or deported unless you pay today.", "Threats, a deadline of today, payment by gift card, crypto or wire, and \"don't hang up\".", "Hang up. Government agencies don't call to demand payment. Call the agency yourself at the number on its official website.", "Someone called saying they're from immigration or the IRS and asked me to pay. Is it real?"],
    fr: ["Faux appels du gouvernement", "Un appelant dit venir de l'immigration, de l'IRS, de la police ou d'un tribunal. Vous devez une amende ou serez arrêté ou expulsé si vous ne payez pas aujourd'hui.", "Des menaces, un délai d'aujourd'hui, un paiement par carte cadeau, crypto ou virement, et « ne raccrochez pas ».", "Raccrochez. Les administrations n'appellent pas pour exiger un paiement. Rappelez l'administration au numéro de son site officiel.", "Quelqu'un m'a appelé en disant venir de l'immigration ou de l'IRS et m'a demandé de payer. Est-ce vrai ?"],
  }],
  [FileWarning, "#a64fd9", {
    en: ["Fake immigration help", "A \"notario\", consultant or agency promises papers, a green card or a fast visa for a fee, and files wrong or false forms.", "Promises of guaranteed results; they keep your original documents; they're not a lawyer or a DOJ-accredited representative.", "Only use a licensed lawyer or an accredited representative. Never sign blank forms or forms with false information.", "How do I check that someone offering immigration help is a real lawyer or accredited representative?"],
    fr: ["Fausse aide à l'immigration", "Un « notario », consultant ou agence promet des papiers, une carte verte ou un visa rapide contre de l'argent, et dépose des formulaires faux ou erronés.", "Des résultats garantis ; ils gardent vos documents originaux ; ce n'est ni un avocat ni un représentant agréé par le ministère de la Justice.", "Passez uniquement par un avocat ou un représentant agréé. Ne signez jamais de formulaire vide ou contenant de fausses informations.", "Comment vérifier que quelqu'un qui propose une aide à l'immigration est un vrai avocat ou un représentant agréé ?"],
  }],
  [MessageCircleWarning, "#d9467f", {
    en: ["\"It's me, new number\"", "A message on WhatsApp says it's your child, cousin or friend on a new number, in trouble and needing money now. Sometimes the voice is faked.", "A new number, urgency, and a request to send money to someone else's account.", "Call the person on their old number or ask a question only they would know before you send anything.", "I got a WhatsApp message from a 'family member' on a new number asking for money. How do I check?"],
    fr: ["« C'est moi, nouveau numéro »", "Un message WhatsApp dit que c'est votre enfant, cousin ou ami avec un nouveau numéro, en difficulté et qui a besoin d'argent tout de suite. Parfois la voix est imitée.", "Un nouveau numéro, l'urgence, et une demande d'envoyer l'argent sur le compte de quelqu'un d'autre.", "Appelez la personne sur son ancien numéro ou posez une question qu'elle seule connaît avant d'envoyer quoi que ce soit.", "J'ai reçu un message WhatsApp d'un « membre de la famille » avec un nouveau numéro qui demande de l'argent. Comment vérifier ?"],
  }],
  [Home, "#1f9d61", {
    en: ["Land and house back home", "Land is sold to several buyers, or building money disappears. The seller or relative is far away and you can't check.", "No official title, pressure to pay all at once, photos instead of visits, a seller who won't meet your lawyer.", "Check the title at the land registry, pay in stages as work is done, and have a trusted person visit.", "How do I buy land or build a house back home without being cheated?"],
    fr: ["Terrain et maison au pays", "Un terrain est vendu à plusieurs acheteurs, ou l'argent de la construction disparaît. Le vendeur ou le proche est loin et vous ne pouvez pas vérifier.", "Pas de titre officiel, la pression pour tout payer d'un coup, des photos au lieu de visites, un vendeur qui refuse de voir votre avocat.", "Vérifiez le titre au cadastre, payez par étapes selon l'avancement, et faites visiter par une personne de confiance.", "Comment acheter un terrain ou construire au pays sans me faire arnaquer ?"],
  }],
  [Users, "#5a3fd4", {
    en: ["Likelemba that disappears", "An organizer collects everyone's money and vanishes, or someone receives the pot early and stops paying.", "Strangers in the group, no written rules, no record of who paid and who received.", "Save only with people you know, write the rules, and keep the record in onSave so everyone sees who paid.", "How do I protect my likelemba group from someone taking the pot and disappearing?"],
    fr: ["Likelemba qui disparaît", "Un organisateur collecte l'argent de tous et disparaît, ou quelqu'un reçoit la cagnotte tôt et arrête de payer.", "Des inconnus dans le groupe, pas de règles écrites, pas de trace de qui a payé et qui a reçu.", "N'épargnez qu'avec des gens que vous connaissez, écrivez les règles, et tenez le registre dans onSave pour que tous voient qui a payé.", "Comment protéger mon groupe likelemba contre quelqu'un qui prend la cagnotte et disparaît ?"],
  }],
  [Hammer, "#4f7a8a", {
    en: ["Fake jobs and checks", "A job pays you with a check that's too big and asks you to send back the difference. The check bounces days later and you owe the bank.", "You pay for training or equipment first; a check for more than you're owed; work that is just moving money.", "Never send money back from a check. Real employers don't ask you to pay to start.", "A new job sent me a check and asked me to send part of it back. Is this a scam?"],
    fr: ["Faux emplois et faux chèques", "Un emploi vous paie par un chèque trop élevé et vous demande de renvoyer la différence. Le chèque est rejeté quelques jours plus tard et vous devez l'argent à la banque.", "Vous payez d'abord une formation ou du matériel ; un chèque supérieur à ce qu'on vous doit ; un travail qui consiste à faire passer de l'argent.", "Ne renvoyez jamais d'argent d'un chèque. Un vrai employeur ne vous fait pas payer pour commencer.", "Un nouvel emploi m'a envoyé un chèque et m'a demandé d'en renvoyer une partie. Est-ce une arnaque ?"],
  }],
  [Wallet, "#c2410c", {
    en: ["Loans and \"credit repair\" fees", "A company promises a loan or a better credit score if you pay a fee first, then disappears.", "Fees before any service, \"guaranteed approval\", promises to remove true late payments.", "Legit lenders don't charge before the loan. You can fix report errors yourself for free.", "A company offered to fix my credit or give me a loan if I pay first. Is it legit?"],
    fr: ["Prêts et frais de « réparation de crédit »", "Une société promet un prêt ou un meilleur score si vous payez des frais d'abord, puis disparaît.", "Des frais avant tout service, une « approbation garantie », la promesse d'effacer de vrais retards.", "Les vrais prêteurs ne font pas payer avant le prêt. Vous pouvez corriger vous-même les erreurs gratuitement.", "Une société propose de réparer mon crédit ou de me prêter si je paie d'abord. Est-ce sérieux ?"],
  }],
];

// Checked against official releases and news reports (November 2026).
const CASES = [
  {
    url: "https://ag.ny.gov/press-release/2026/attorney-general-james-wins-13-billion-judgment-against-crypto-scammers-who",
    src: "New York Attorney General",
    en: ["Crypto \"trading\" platform that targeted the Haitian community", "NovaTech recruited through prayer groups, WhatsApp chats and social media, promising high returns and bonuses for bringing in others. Hundreds of thousands of people invested, including about 11,000 New Yorkers. In November 2026 a New York court ordered its founders to pay $1.37 billion."],
    fr: ["Plateforme de « trading » crypto qui visait la communauté haïtienne", "NovaTech recrutait via des groupes de prière, des discussions WhatsApp et les réseaux sociaux, avec des gains élevés et des bonus pour faire venir d'autres personnes. Des centaines de milliers de personnes ont investi, dont environ 11 000 New-Yorkais. En novembre 2026, un tribunal de New York a condamné ses fondateurs à payer 1,37 milliard de dollars."],
  },
  {
    url: "https://www.justice.gov/opa/pr/peruvian-national-sentenced-transnational-government-imposter-scheme-defrauded-thousands-us",
    src: "U.S. Department of Justice",
    en: ["Call center that posed as U.S. officials", "Callers offered free tablets and English courses to Spanish-speaking U.S. residents, then posed as officials and lawyers threatening arrest, court and immigration trouble. More than 30,000 people lost $15 million. In November 2026 a call center operator was sentenced to 8 years in prison."],
    fr: ["Centre d'appels qui se faisait passer pour des agents américains", "Les appelants offraient des tablettes et des cours d'anglais gratuits à des hispanophones aux États-Unis, puis se faisaient passer pour des agents et avocats en menaçant d'arrestation, de procès et de problèmes d'immigration. Plus de 30 000 personnes ont perdu 15 millions de dollars. En novembre 2026, une opératrice de centre d'appels a été condamnée à 8 ans de prison."],
  },
  {
    url: "https://www.fox35orlando.com/news/fake-immigration-experts-arrested-florida-department-justice-says",
    src: "FOX 35 Orlando",
    en: ["Immigration help company charged in Florida", "Thirteen people tied to a Florida company that sold immigration services, mainly to Brazilian immigrants, were charged in federal court in fall 2026 with wire fraud and visa fraud. Reports say it collected about $20 million. These are charges, not proven in court."],
    fr: ["Société d'aide à l'immigration poursuivie en Floride", "Treize personnes liées à une société de Floride qui vendait des services d'immigration, surtout à des Brésiliens, ont été inculpées devant un tribunal fédéral à l'automne 2026 pour fraude électronique et fraude aux visas. Selon la presse, elle aurait encaissé environ 20 millions de dollars. Ce sont des accusations, non prouvées en justice."],
  },
];

const REPORT = [
  ["https://reportfraud.ftc.gov", "ReportFraud.ftc.gov", { en: "Any scam or bad business (FTC)", fr: "Toute arnaque ou mauvaise pratique (FTC)" }],
  ["https://www.ic3.gov", "ic3.gov", { en: "Online, crypto and investment fraud (FBI)", fr: "Fraude en ligne, crypto et investissement (FBI)" }],
  ["https://www.uscis.gov/scams-fraud-and-misconduct", "uscis.gov", { en: "Immigration scams and fake help (USCIS)", fr: "Arnaques à l'immigration et fausse aide (USCIS)" }],
];

const KIND_ICON = { crypto: Bitcoin, gift_card: Gift, wire: Landmark, trading: AlertTriangle };

function BankCheck() {
  const t = useT();
  const lang = useLang();
  const api = useApi();
  const [v, setV] = useState(null);
  useEffect(() => {
    api
      .finScamCheck(todayISO())
      .then(setV)
      .catch(() => setV(false));
  }, [api]);
  if (v === null)
    return (
      <p className="flex justify-center py-3 text-os-muted">
        <Loader2 className="h-5 w-5 animate-spin" />
      </p>
    );
  if (!v) return null;
  const some = v.flags.length > 0;
  return (
    <section className={cn(card, "p-4", some && "border-os-warn/40")}>
      <h2 className="flex items-center gap-2 text-[15px] font-bold">
        {some ? <AlertTriangle className="h-5 w-5 text-os-warn" aria-hidden="true" /> : <ShieldCheck className="h-5 w-5 text-[#1f9d61]" aria-hidden="true" />}
        {t("scBank", { days: v.days })}
      </h2>
      <p className="mt-1 text-[13px] leading-snug text-os-muted">{!v.connected ? t("scBankConnect") : some ? t("scBankSome") : t("scBankNone")}</p>
      {some && (
        <ul className="mt-2 divide-y divide-os-line">
          {v.flags.map((f, i) => {
            const Icon = KIND_ICON[f.kind] || AlertTriangle;
            return (
              <li key={`${f.date}${f.name}${i}`} className="flex items-center gap-3 py-2">
                <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-os-warn-soft text-os-warn">
                  <Icon className="h-4.5 w-4.5" aria-hidden="true" />
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-[14px] font-semibold">{f.name}</span>
                  <span className="block text-[12px] text-os-muted">
                    {t(`scKind_${f.kind}`)} · {f.date}
                  </span>
                </span>
                <span className="os-display shrink-0 text-[14px] font-bold">{money(f.amount_cents, f.currency, lang)}</span>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}

function ScamType({ icon: Icon, color, text }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [title, how, signs, todo, ask] = text;
  return (
    <li>
      <button type="button" onClick={() => setOpen((x) => !x)} aria-expanded={open} className="flex w-full items-center gap-3 p-3 text-left">
        <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl" style={{ background: `${color}1f`, color }}>
          <Icon className="h-5 w-5" aria-hidden="true" />
        </span>
        <span className="min-w-0 flex-1 text-[14.5px] font-bold">{title}</span>
        <ChevronDown className={cn("h-5 w-5 shrink-0 text-os-muted transition", open && "rotate-180")} aria-hidden="true" />
      </button>
      {open && (
        <div className="space-y-2 px-3 pb-3 text-[13px] leading-snug">
          <p>
            <b>{t("scHow")}.</b> {how}
          </p>
          <p>
            <b>{t("scSigns")}.</b> {signs}
          </p>
          <p>
            <b>{t("scDo")}.</b> {todo}
          </p>
          <Link to={askLink(ask)} className="inline-flex h-9 items-center gap-1.5 rounded-full bg-os-brand-soft px-3.5 text-[13px] font-semibold text-os-brand-ink">
            <Sparkles className="h-4 w-4" /> {t("crAsk")}
          </Link>
        </div>
      )}
    </li>
  );
}

export default function ScamPage() {
  const t = useT();
  const lang = useLang() === "fr" ? "fr" : "en";
  const navigate = useNavigate();
  const [text, setText] = useState("");
  const check = (e) => {
    e.preventDefault();
    const x = text.trim();
    if (x) navigate(askLink(t("scCheckAsk", { text: x.slice(0, 3000) })));
  };

  return (
    <div className="space-y-4 pt-2">
      <ToolHeader tool="/onsave/scams" title={t("scTitle")} body={t("scBody")} />

      <form onSubmit={check} className="rounded-3xl bg-os-deep p-4 text-white">
        <label htmlFor="scam-text" className="flex items-center gap-2 text-[16px] font-bold">
          <HeartCrack className="h-5 w-5 text-os-mint" aria-hidden="true" /> {t("scCheck")}
        </label>
        <p className="mt-1 text-[13px] text-os-deep-muted">{t("scCheckBody")}</p>
        <div className="mt-3 flex items-end gap-2">
          <textarea
            id="scam-text"
            rows={3}
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder={t("scCheckPh")}
            className="min-h-20 min-w-0 flex-1 resize-none rounded-2xl border border-white/15 bg-white/10 px-3.5 py-2.5 text-base text-white outline-none placeholder:text-white/50 focus:border-white/40"
          />
          <button type="submit" disabled={!text.trim()} aria-label={t("scCheckBtn")} className="flex h-11 w-11 shrink-0 items-center justify-center rounded-full bg-white text-[#241a4f] disabled:opacity-40">
            <ArrowUp className="h-5 w-5" />
          </button>
        </div>
      </form>

      <BankCheck />

      <section className={cn(card, "p-4")}>
        <h2 className="text-[15px] font-bold">{t("scFlags")}</h2>
        <ul className="mt-2 space-y-1.5">
          {FLAGS[lang].map((f) => (
            <li key={f} className="flex items-start gap-2 text-[13.5px] leading-snug">
              <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-os-warn" aria-hidden="true" /> {f}
            </li>
          ))}
        </ul>
      </section>

      <section>
        <h2 className="mb-2 os-display text-[19px] font-extrabold">{t("scTypes")}</h2>
        <ul className={cn(card, "divide-y divide-os-line overflow-hidden")}>
          {TYPES.map(([icon, color, text]) => (
            <ScamType key={text.en[0]} icon={icon} color={color} text={text[lang]} />
          ))}
        </ul>
      </section>

      <section>
        <h2 className="mb-2 os-display text-[19px] font-extrabold">{t("scCases")}</h2>
        <div className="space-y-2.5">
          {CASES.map((c) => (
            <article key={c.url} className={cn(card, "p-4")}>
              <h3 className="text-[14.5px] font-bold leading-snug">{c[lang][0]}</h3>
              <p className="mt-1 text-[13px] leading-snug text-os-muted">{c[lang][1]}</p>
              <a href={c.url} target="_blank" rel="noopener noreferrer" className="mt-2 inline-flex items-center gap-1 text-[12.5px] font-semibold text-os-brand">
                {t("scSource")}: {c.src} <ExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
              </a>
            </article>
          ))}
        </div>
      </section>

      <section className={cn(card, "p-4")}>
        <h2 className="text-[15px] font-bold">{t("scReport")}</h2>
        <p className="mt-1 text-[13px] text-os-muted">{t("scReportBody")}</p>
        <ul className="mt-3 space-y-2">
          <li className="rounded-2xl bg-os-line-soft p-3">
            <span className="flex items-center gap-2 text-[14px] font-bold">
              <Phone className="h-4 w-4 text-os-brand" aria-hidden="true" /> {t("scBankCall")}
            </span>
            <span className="block text-[12.5px] text-os-muted">{t("scBankCallBody")}</span>
          </li>
          {REPORT.map(([url, label, body]) => (
            <li key={url}>
              <a href={url} target="_blank" rel="noopener noreferrer" className="flex items-center gap-2 rounded-2xl bg-os-line-soft p-3 hover:bg-os-brand-soft">
                <span className="min-w-0 flex-1">
                  <span className="block text-[14px] font-bold text-os-brand">{label}</span>
                  <span className="block text-[12.5px] text-os-muted">{body[lang]}</span>
                </span>
                <ExternalLink className="h-4 w-4 shrink-0 text-os-muted" aria-hidden="true" />
              </a>
            </li>
          ))}
        </ul>
      </section>

      <p className="px-2 text-center text-[11.5px] text-os-muted">{t("scNote")}</p>
    </div>
  );
}
