// Package world fetches public economic data about African countries for
// "Invest back home": World Bank indicators and today's exchange rate from
// the US dollar. No keys needed; results are cached for half a day.
package world

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

type country struct {
	Name     string
	NameFr   string
	ISO2     string
	Currency string
}

// Countries people in the diaspora most often send money to.
var countries = map[string]country{
	"COD": {"DR Congo", "RD Congo", "CD", "CDF"},
	"COG": {"Congo-Brazzaville", "Congo-Brazzaville", "CG", "XAF"},
	"AGO": {"Angola", "Angola", "AO", "AOA"},
	"BDI": {"Burundi", "Burundi", "BI", "BIF"},
	"CMR": {"Cameroon", "Cameroun", "CM", "XAF"},
	"CIV": {"Côte d'Ivoire", "Côte d'Ivoire", "CI", "XOF"},
	"ETH": {"Ethiopia", "Éthiopie", "ET", "ETB"},
	"GHA": {"Ghana", "Ghana", "GH", "GHS"},
	"GIN": {"Guinea", "Guinée", "GN", "GNF"},
	"KEN": {"Kenya", "Kenya", "KE", "KES"},
	"MLI": {"Mali", "Mali", "ML", "XOF"},
	"NGA": {"Nigeria", "Nigeria", "NG", "NGN"},
	"RWA": {"Rwanda", "Rwanda", "RW", "RWF"},
	"SEN": {"Senegal", "Sénégal", "SN", "XOF"},
	"TZA": {"Tanzania", "Tanzanie", "TZ", "TZS"},
	"UGA": {"Uganda", "Ouganda", "UG", "UGX"},
	"ZAF": {"South Africa", "Afrique du Sud", "ZA", "ZAR"},
	"ZMB": {"Zambia", "Zambie", "ZM", "ZMW"},
	"ZWE": {"Zimbabwe", "Zimbabwe", "ZW", "ZWG"},
}

// World Bank indicators shown on the page, in order.
var indicators = []struct{ key, code string }{
	{"gdp_growth", "NY.GDP.MKTP.KD.ZG"},     // GDP growth, % a year
	{"inflation", "FP.CPI.TOTL.ZG"},         // consumer prices, % a year
	{"lending_rate", "FR.INR.LEND"},         // bank lending rate, %
	{"remittances", "BX.TRF.PWKR.DT.GD.ZS"}, // money sent home, % of GDP
	{"urban_growth", "SP.URB.GROW"},         // city population growth, % a year
	{"electricity", "EG.ELC.ACCS.ZS"},       // people with electricity, %
}

type Indicator struct {
	Key   string   `json:"key"`
	Value *float64 `json:"value"` // nil when the World Bank has no figure
	Year  string   `json:"year,omitempty"`
}

type Country struct {
	Code       string      `json:"code"`
	ISO2       string      `json:"iso2"`
	Name       string      `json:"name"`
	NameFr     string      `json:"name_fr"`
	Currency   string      `json:"currency"`
	Indicators []Indicator `json:"indicators"`
	USDRate    *float64    `json:"usd_rate"` // 1 USD in the local currency
	RateDate   string      `json:"rate_date,omitempty"`
}

type Summary struct {
	Code     string `json:"code"`
	ISO2     string `json:"iso2"`
	Name     string `json:"name"`
	NameFr   string `json:"name_fr"`
	Currency string `json:"currency"`
}

var ErrUnknown = errors.New("unknown country")

type Service struct {
	http     *http.Client
	wbURL    string // World Bank API base
	fxURL    string // exchange rates base
	ttl      time.Duration
	mu       sync.Mutex
	cache    map[string]cached
	inflight map[string]*sync.WaitGroup
}

type cached struct {
	at time.Time
	c  *Country
}

func New() *Service {
	return &Service{
		http:     &http.Client{Timeout: 10 * time.Second},
		wbURL:    "https://api.worldbank.org/v2",
		fxURL:    "https://open.er-api.com/v6/latest/USD",
		ttl:      12 * time.Hour,
		cache:    map[string]cached{},
		inflight: map[string]*sync.WaitGroup{},
	}
}

// List returns the supported countries, by English name.
func (s *Service) List() []Summary {
	out := make([]Summary, 0, len(countries))
	for code, c := range countries {
		out = append(out, Summary{code, c.ISO2, c.Name, c.NameFr, c.Currency})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Country returns indicators and the dollar rate for one country (ISO3 code).
// A source that fails leaves its figures empty rather than failing the page.
func (s *Service) Country(ctx context.Context, code string) (*Country, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	meta, ok := countries[code]
	if !ok {
		return nil, ErrUnknown
	}
	for {
		s.mu.Lock()
		if c, ok := s.cache[code]; ok && time.Since(c.at) < s.ttl {
			s.mu.Unlock()
			return c.c, nil
		}
		if wg, busy := s.inflight[code]; busy {
			s.mu.Unlock()
			wg.Wait()
			continue
		}
		wg := &sync.WaitGroup{}
		wg.Add(1)
		s.inflight[code] = wg
		s.mu.Unlock()

		c := s.fetch(ctx, code, meta)

		s.mu.Lock()
		delete(s.inflight, code)
		if c.USDRate != nil || hasAny(c.Indicators) {
			s.cache[code] = cached{time.Now(), c}
		}
		s.mu.Unlock()
		wg.Done()
		return c, nil
	}
}

func hasAny(list []Indicator) bool {
	for _, x := range list {
		if x.Value != nil {
			return true
		}
	}
	return false
}

func (s *Service) fetch(ctx context.Context, code string, meta country) *Country {
	out := &Country{Code: code, ISO2: meta.ISO2, Name: meta.Name, NameFr: meta.NameFr, Currency: meta.Currency, Indicators: make([]Indicator, len(indicators))}
	var wg sync.WaitGroup
	for i, ind := range indicators {
		out.Indicators[i] = Indicator{Key: ind.key}
		wg.Add(1)
		go func(i int, ind string) {
			defer wg.Done()
			v, year, err := s.indicator(ctx, code, ind)
			if err == nil {
				out.Indicators[i].Value, out.Indicators[i].Year = v, year
			}
		}(i, ind.code)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		if rate, date, err := s.rate(ctx, meta.Currency); err == nil {
			out.USDRate, out.RateDate = rate, date
		}
	}()
	wg.Wait()
	return out
}

func (s *Service) getJSON(ctx context.Context, url string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	res, err := s.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: status %d", url, res.StatusCode)
	}
	return json.NewDecoder(res.Body).Decode(v)
}

// indicator returns the most recent non-empty value and its year.
func (s *Service) indicator(ctx context.Context, code, ind string) (*float64, string, error) {
	var raw []json.RawMessage
	if err := s.getJSON(ctx, fmt.Sprintf("%s/country/%s/indicator/%s?format=json&mrnev=1", s.wbURL, code, ind), &raw); err != nil {
		return nil, "", err
	}
	if len(raw) < 2 {
		return nil, "", errors.New("no data")
	}
	var rows []struct {
		Date  string   `json:"date"`
		Value *float64 `json:"value"`
	}
	if err := json.Unmarshal(raw[1], &rows); err != nil {
		return nil, "", err
	}
	for _, r := range rows {
		if r.Value != nil {
			return r.Value, r.Date, nil
		}
	}
	return nil, "", errors.New("no data")
}

func (s *Service) rate(ctx context.Context, currency string) (*float64, string, error) {
	var body struct {
		Result string             `json:"result"`
		Unix   int64              `json:"time_last_update_unix"`
		Rates  map[string]float64 `json:"rates"`
	}
	if err := s.getJSON(ctx, s.fxURL, &body); err != nil {
		return nil, "", err
	}
	r, ok := body.Rates[currency]
	if body.Result != "success" || !ok {
		return nil, "", errors.New("no rate")
	}
	return &r, time.Unix(body.Unix, 0).UTC().Format("2006-01-02"), nil
}
