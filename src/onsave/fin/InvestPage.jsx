import { Link } from "react-router-dom";
import { Briefcase, Building2, ChevronRight, Hammer, Landmark, Loader2, School, Users } from "lucide-react";
import { useLang, useT } from "@/lib/i18n";
import { cn } from "@/lib/utils";
import { card } from "../ui";
import { AskButton, CountrySelect, ToolHeader, askLink, countryName, useCountry, useHomeCountry } from "./ToolPages";

// Invest back home: country figures, ideas to plan with Mayele, and saving
// for it together in a likelemba.

const IDEAS = [
  ["build", Hammer, "#e0852b"],
  ["land", Building2, "#2f7de1"],
  ["business", Briefcase, "#a64fd9"],
  ["bonds", Landmark, "#1f9d61"],
  ["projects", School, "#d9467f"],
];

const val = (data, key) => data?.indicators.find((x) => x.key === key)?.value;

// Plain-language readings of the figures.
function readings(data) {
  const out = [];
  const inflation = val(data, "inflation");
  const lending = val(data, "lending_rate");
  const growth = val(data, "gdp_growth");
  const power = val(data, "electricity");
  if (inflation != null && inflation > 8) out.push("inflation");
  if (lending != null && lending > 12) out.push("lending");
  if (growth != null && growth > 3) out.push("growth");
  if (power != null && power < 60) out.push("power");
  return out;
}

function Figures({ data, name }) {
  const t = useT();
  const lang = useLang();
  const shown = data.indicators.filter((x) => x.value != null);
  if (!shown.length) return null;
  const reads = readings(data);
  return (
    <section className={cn(card, "p-4")}>
      <h2 className="text-[15px] font-bold">{t("invData", { country: name })}</h2>
      <dl className="mt-3 grid grid-cols-2 gap-2">
        {shown.map((x) => (
          <div key={x.key} className="rounded-2xl bg-os-line-soft px-3 py-2.5">
            <dt className="text-[11.5px] text-os-muted">{t(`ind_${x.key}`)}</dt>
            <dd className="os-display text-[18px] font-extrabold leading-tight">
              {x.value.toLocaleString(lang, { maximumFractionDigits: 1 })}
              <span className="text-[11.5px] font-semibold text-os-muted">{t(`indSuffix_${x.key}`)}</span>
            </dd>
            <dd className="text-[10.5px] text-os-muted">{x.year}</dd>
          </div>
        ))}
      </dl>
      {reads.length > 0 && (
        <div className="mt-3 rounded-2xl bg-os-brand-soft p-3">
          <p className="text-[13px] font-bold text-os-brand-ink">{t("invRead")}</p>
          <ul className="mt-1 list-disc space-y-1 pl-4 text-[13px] leading-snug">
            {reads.map((k) => (
              <li key={k}>{t(`invRead_${k}`)}</li>
            ))}
          </ul>
        </div>
      )}
      <p className="mt-2 text-[11px] text-os-muted">{t("invSource")}</p>
    </section>
  );
}

export default function InvestPage() {
  const t = useT();
  const lang = useLang();
  const [code, setCode, list] = useHomeCountry();
  const { data, loading } = useCountry(code);
  const name = countryName(list.find((c) => c.code === code), lang) || data?.name || code;

  return (
    <div className="space-y-4 pt-2">
      <ToolHeader tool="/onsave/invest" title={t("invTitle")} body={t("invBody")} />
      <CountrySelect code={code} setCode={setCode} list={list} />

      {loading ? (
        <p className="flex items-center justify-center gap-2 py-4 text-[13px] text-os-muted">
          <Loader2 className="h-4 w-4 animate-spin" /> {t("invLoading")}
        </p>
      ) : (
        data && <Figures data={data} name={name} />
      )}

      <section className={cn(card, "p-4")}>
        <h2 className="text-[15px] font-bold">{t("invIdeas")}</h2>
        <ul className="mt-2 space-y-2">
          {IDEAS.map(([k, Icon, color]) => (
            <li key={k}>
              <Link to={askLink(t(`invAsk_${k}`, { country: name }))} className="flex items-center gap-3 rounded-2xl bg-os-line-soft p-2.5 transition hover:bg-os-brand-soft active:scale-[0.99]">
                <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl" style={{ background: `${color}1f`, color }}>
                  <Icon className="h-6 w-6" aria-hidden="true" />
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block text-[14.5px] font-bold">{t(`inv_${k}`)}</span>
                  <span className="block text-[12.5px] leading-snug text-os-muted">{t(`inv_${k}Body`)}</span>
                </span>
                <ChevronRight className="h-5 w-5 shrink-0 text-os-muted" aria-hidden="true" />
              </Link>
            </li>
          ))}
        </ul>
      </section>

      <section className="rounded-3xl bg-os-deep p-5 text-white">
        <p className="flex items-center gap-2 text-[16px] font-bold">
          <Users className="h-5 w-5 text-os-mint" aria-hidden="true" /> {t("invGroup")}
        </p>
        <p className="mt-1 text-[13px] leading-relaxed text-os-deep-muted">{t("invGroupBody")}</p>
        <Link to="/onsave/new" className="mt-3 inline-flex h-11 items-center rounded-full bg-white px-5 text-[14px] font-bold text-[#241a4f]">
          {t("invGroupBtn")}
        </Link>
      </section>

      <section className={cn(card, "p-4")}>
        <p className="text-[15px] font-bold">{t("invPlan")}</p>
        <p className="mt-1 text-[13px] text-os-muted">{t("invPlanBody")}</p>
        <div className="mt-3">
          <AskButton to={askLink(t("invPlanAsk", { country: name }), true)} dark={false}>
            {t("invPlanBtn")}
          </AskButton>
        </div>
      </section>

      <p className="px-2 text-center text-[11.5px] text-os-muted">{t("invWarn")}</p>
    </div>
  );
}
