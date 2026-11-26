import { useEffect, useRef, useState } from "react";
import { BadgeDollarSign, Calculator, CreditCard, Globe2, PiggyBank, ReceiptText, Sprout, Target } from "lucide-react";
import { useLang } from "@/lib/i18n";
import { cn } from "@/lib/utils";

// My Finances: questions grouped by topic. Swipe the panels left and right, or
// tap a topic. Each question is [short label, what is sent to Mayele].

const TOPICS = [
  {
    id: "spending",
    icon: ReceiptText,
    color: "#2f7de1",
    en: ["Spending", [
      ["Top spending this month", "Where did I spend the most this month, and what stands out?"],
      ["Where I shop most", "Which stores and merchants do I spend the most at, and how could I spend less there?"],
      ["My subscriptions", "List my subscriptions and recurring bills, and tell me which ones I could cancel."],
      ["Grocery check", "How much am I spending on groceries compared with last month, and how can I lower it?"],
      ["Eating out", "How much do I spend eating out and on delivery? Give me a realistic limit."],
    ]],
    fr: ["Dépenses", [
      ["Mes plus grosses dépenses", "Où ai-je le plus dépensé ce mois-ci, et qu'est-ce qui ressort ?"],
      ["Où j'achète le plus", "Dans quels magasins est-ce que je dépense le plus, et comment dépenser moins ?"],
      ["Mes abonnements", "Liste mes abonnements et factures récurrentes, et dis-moi lesquels je pourrais résilier."],
      ["Courses alimentaires", "Combien je dépense en courses par rapport au mois dernier, et comment réduire ?"],
      ["Restaurants", "Combien je dépense en restaurants et livraisons ? Donne-moi une limite réaliste."],
    ]],
  },
  {
    id: "budget",
    icon: Calculator,
    color: "#5a3fd4",
    en: ["Budget", [
      ["Am I on track?", "Am I on track with my budget this month? What should I watch?"],
      ["Make me a budget", "Make me a monthly budget based on my real income and spending."],
      ["Safe to spend", "How much can I safely spend per day until the end of the month?"],
      ["Spend 10% less", "Give me a plan to spend 10% less next month without cutting what matters."],
      ["Bills coming up", "Which bills are coming up before the end of the month, and can I cover them?"],
    ]],
    fr: ["Budget", [
      ["Suis-je dans les clous ?", "Est-ce que je respecte mon budget ce mois-ci ? À quoi dois-je faire attention ?"],
      ["Fais-moi un budget", "Fais-moi un budget mensuel basé sur mes vrais revenus et dépenses."],
      ["Combien puis-je dépenser", "Combien puis-je dépenser par jour sans risque jusqu'à la fin du mois ?"],
      ["Dépenser 10 % de moins", "Donne-moi un plan pour dépenser 10 % de moins le mois prochain sans couper l'essentiel."],
      ["Factures à venir", "Quelles factures arrivent avant la fin du mois, et puis-je les payer ?"],
    ]],
  },
  {
    id: "income",
    icon: BadgeDollarSign,
    color: "#0b8a5a",
    en: ["Income", [
      ["Earn more each month", "Look at my income and suggest realistic ways to earn $500 to $1,500 more per month."],
      ["Side income ideas", "What side income could I start with my skills and languages, and what would it pay?"],
      ["Ask for a raise", "Help me prepare to ask for a raise: what to say and when."],
      ["My diploma from home", "How do I get my degree from my home country recognized in the US to earn more?"],
      ["Taxes on side income", "How are taxes on side income handled, and how much should I set aside?"],
    ]],
    fr: ["Revenus", [
      ["Gagner plus chaque mois", "Regarde mes revenus et propose des moyens réalistes de gagner 500 à 1 500 $ de plus par mois."],
      ["Idées de revenu d'appoint", "Quel revenu d'appoint puis-je lancer avec mes compétences et mes langues, et combien ça rapporte ?"],
      ["Demander une augmentation", "Aide-moi à préparer une demande d'augmentation : quoi dire et quand."],
      ["Mon diplôme du pays", "Comment faire reconnaître mon diplôme de mon pays d'origine pour gagner plus ?"],
      ["Impôts sur le revenu d'appoint", "Comment sont imposés les revenus d'appoint, et combien dois-je mettre de côté ?"],
    ]],
  },
  {
    id: "credit",
    icon: CreditCard,
    color: "#d64545",
    en: ["Credit & debt", [
      ["What drives my score", "What drives my credit score, and what can I do this month to raise it?"],
      ["Card payoff plan", "Make me a plan to pay off my credit cards as fast as possible."],
      ["New to US credit", "I'm new to the US credit system. How do I build credit from zero?"],
      ["Ready for a big loan?", "Am I ready for a car loan or mortgage? What would lenders look at?"],
      ["Never miss a payment", "How do I set things up so I never miss a payment?"],
    ]],
    fr: ["Crédit et dettes", [
      ["Mon score de crédit", "Qu'est-ce qui influence mon score de crédit, et que faire ce mois-ci pour l'améliorer ?"],
      ["Rembourser mes cartes", "Fais-moi un plan pour rembourser mes cartes de crédit le plus vite possible."],
      ["Nouveau au crédit américain", "Je découvre le système de crédit américain. Comment construire un historique à partir de zéro ?"],
      ["Prêt auto ou maison ?", "Suis-je prêt pour un prêt auto ou immobilier ? Que regardent les prêteurs ?"],
      ["Ne jamais rater un paiement", "Comment m'organiser pour ne jamais rater un paiement ?"],
    ]],
  },
  {
    id: "home",
    icon: Globe2,
    color: "#c2489b",
    en: ["Family back home", [
      ["What I sent home", "How much have I sent home in the last 6 months, and what did it cost me?"],
      ["Budget for family", "Help me set a monthly amount for family back home that my budget can handle."],
      ["Say no kindly", "A relative asked for money I can't afford right now. Help me answer kindly."],
      ["Cheaper transfers", "How can I pay less in fees and exchange rates when I send money home?"],
      ["Emergency at home", "How do I prepare for a family emergency back home without going into debt?"],
    ]],
    fr: ["Famille au pays", [
      ["Ce que j'ai envoyé", "Combien ai-je envoyé au pays ces 6 derniers mois, et combien ça m'a coûté ?"],
      ["Budget pour la famille", "Aide-moi à fixer un montant mensuel pour la famille au pays que mon budget peut supporter."],
      ["Dire non gentiment", "Un proche m'a demandé de l'argent que je ne peux pas donner maintenant. Aide-moi à répondre gentiment."],
      ["Transferts moins chers", "Comment payer moins de frais et de taux de change quand j'envoie de l'argent ?"],
      ["Urgence au pays", "Comment me préparer à une urgence familiale au pays sans m'endetter ?"],
    ]],
  },
  {
    id: "invest",
    icon: Sprout,
    color: "#2e9d5b",
    en: ["Invest", [
      ["Build a house back home", "How do I plan and fund building a house back home safely from abroad?"],
      ["Buy land safely", "How do I buy land back home without being cheated?"],
      ["Start investing here", "I want to start investing here. Explain 401(k), IRA and index funds for my situation."],
      ["Business back home", "How could I start a small business back home and manage it from abroad?"],
      ["How much can I invest?", "Based on my money, how much could I invest each month?"],
    ]],
    fr: ["Investir", [
      ["Construire au pays", "Comment planifier et financer la construction d'une maison au pays depuis l'étranger, en sécurité ?"],
      ["Acheter un terrain", "Comment acheter un terrain au pays sans me faire arnaquer ?"],
      ["Commencer à investir ici", "Je veux commencer à investir ici. Explique 401(k), IRA et fonds indiciels pour ma situation."],
      ["Entreprise au pays", "Comment lancer une petite entreprise au pays et la gérer depuis l'étranger ?"],
      ["Combien investir ?", "Vu mes finances, combien pourrais-je investir chaque mois ?"],
    ]],
  },
  {
    id: "save",
    icon: PiggyBank,
    color: "#e0852b",
    en: ["Save", [
      ["Emergency fund", "Make me a plan to build a 3-month emergency fund."],
      ["Start a likelemba", "Would a likelemba help me save? How much could I put in each month?"],
      ["Trip home", "Help me save for a trip home: how much and by when."],
      ["School fees", "Help me plan for school fees, here or back home."],
      ["Save what's left", "How much could I move to savings at the end of this month?"],
    ]],
    fr: ["Épargner", [
      ["Fonds d'urgence", "Fais-moi un plan pour constituer un fonds d'urgence de 3 mois."],
      ["Lancer une likelemba", "Une likelemba m'aiderait-elle à épargner ? Combien pourrais-je mettre chaque mois ?"],
      ["Voyage au pays", "Aide-moi à épargner pour un voyage au pays : combien et pour quand."],
      ["Frais scolaires", "Aide-moi à prévoir les frais scolaires, ici ou au pays."],
      ["Épargner le reste", "Combien pourrais-je mettre de côté à la fin de ce mois ?"],
    ]],
  },
  {
    id: "plan",
    icon: Target,
    color: "#4f7a8a",
    en: ["Planning", [
      ["Big purchase", "I want to buy something big. Help me plan when I can afford it."],
      ["Immigration costs", "Help me plan for immigration costs like visa, green card or citizenship fees."],
      ["Retirement", "Am I saving enough for retirement, here or back home?"],
      ["Life insurance", "Do I need life insurance to protect my family here and back home?"],
      ["My 12-month plan", "Make me a simple 12-month money plan with monthly steps."],
    ]],
    fr: ["Planifier", [
      ["Gros achat", "Je veux faire un gros achat. Aide-moi à savoir quand je pourrai me le permettre."],
      ["Frais d'immigration", "Aide-moi à prévoir les frais d'immigration : visa, carte verte ou naturalisation."],
      ["Retraite", "Est-ce que j'épargne assez pour la retraite, ici ou au pays ?"],
      ["Assurance vie", "Ai-je besoin d'une assurance vie pour protéger ma famille ici et au pays ?"],
      ["Mon plan sur 12 mois", "Fais-moi un plan financier simple sur 12 mois, avec des étapes par mois."],
    ]],
  },
];

export default function FinTopics({ onAsk }) {
  const lang = useLang() === "fr" ? "fr" : "en";
  const [active, setActive] = useState(0);
  const panels = useRef(null);
  const chips = useRef(null);

  // Keep the active topic chip in view.
  useEffect(() => {
    chips.current?.children[active]?.scrollIntoView({ block: "nearest", inline: "center", behavior: "smooth" });
  }, [active]);

  const go = (i) => {
    const el = panels.current;
    if (el) el.scrollTo({ left: i * el.clientWidth, behavior: "smooth" });
    setActive(i);
  };
  const onScroll = (e) => {
    const el = e.currentTarget;
    const i = Math.round(el.scrollLeft / Math.max(el.clientWidth, 1));
    if (i !== active) setActive(i);
  };

  return (
    <div className="w-full">
      <div ref={chips} role="tablist" className="-mx-4 flex gap-2 overflow-x-auto px-4 pb-1 [scrollbar-width:none]">
        {TOPICS.map((x, i) => (
          <button
            key={x.id}
            type="button"
            role="tab"
            aria-selected={active === i}
            onClick={() => go(i)}
            className={cn(
              "h-10 shrink-0 rounded-full border px-4 text-[13.5px] font-semibold transition",
              active === i ? "border-os-ink bg-os-ink text-os-bg" : "border-os-line bg-os-card text-os-muted hover:text-os-ink"
            )}
          >
            {x[lang][0]}
          </button>
        ))}
      </div>
      <div ref={panels} onScroll={onScroll} className="mt-3 flex snap-x snap-mandatory overflow-x-auto [scrollbar-width:none]">
        {TOPICS.map((x, i) => {
          const Icon = x.icon;
          return (
            <ul key={x.id} role="tabpanel" aria-label={x[lang][0]} inert={active !== i} className="grid w-full shrink-0 snap-start content-start gap-2">
              {x[lang][1].map(([label, q]) => (
                <li key={label}>
                  <button
                    type="button"
                    onClick={() => onAsk(q)}
                    className="flex w-full items-center gap-3 rounded-2xl border border-os-line bg-os-card px-4 py-3 text-left text-[14.5px] font-medium transition hover:border-os-brand/40 active:scale-[0.99]"
                  >
                    <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl" style={{ background: `${x.color}1f`, color: x.color }}>
                      <Icon className="h-4 w-4" aria-hidden="true" />
                    </span>
                    {label}
                  </button>
                </li>
              ))}
            </ul>
          );
        })}
      </div>
      <div className="mt-3 flex justify-center gap-1.5" aria-hidden="true">
        {TOPICS.map((x, i) => (
          <span key={x.id} className={cn("h-1.5 rounded-full transition-all", active === i ? "w-5 bg-os-brand" : "w-1.5 bg-os-line")} />
        ))}
      </div>
    </div>
  );
}
