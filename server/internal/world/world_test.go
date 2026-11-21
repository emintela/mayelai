package world

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func testService(t *testing.T, calls *int32) *Service {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(calls, 1)
		switch {
		case strings.Contains(r.URL.Path, "/fx"):
			w.Write([]byte(`{"result":"success","time_last_update_unix":1763596800,"rates":{"CDF":2300.5,"XAF":600}}`))
		case strings.Contains(r.URL.Path, "NY.GDP.MKTP.KD.ZG"):
			w.Write([]byte(`[{"page":1},[{"date":"2025","value":5.75}]]`))
		case strings.Contains(r.URL.Path, "FP.CPI.TOTL.ZG"):
			w.Write([]byte(`[{"page":1},[{"date":"2016","value":null}]]`))
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	t.Cleanup(srv.Close)
	s := New()
	s.wbURL = srv.URL + "/wb"
	s.fxURL = srv.URL + "/fx"
	return s
}

func TestCountry(t *testing.T) {
	var calls int32
	s := testService(t, &calls)
	c, err := s.Country(context.Background(), "cod")
	if err != nil {
		t.Fatal(err)
	}
	if c.Code != "COD" || c.Currency != "CDF" || c.ISO2 != "CD" {
		t.Fatalf("meta = %+v", c)
	}
	if c.USDRate == nil || *c.USDRate != 2300.5 || c.RateDate != "2025-11-20" {
		t.Fatalf("rate = %v %s", c.USDRate, c.RateDate)
	}
	if len(c.Indicators) != len(indicators) {
		t.Fatalf("indicators = %d", len(c.Indicators))
	}
	gdp := c.Indicators[0]
	if gdp.Key != "gdp_growth" || gdp.Value == nil || *gdp.Value != 5.75 || gdp.Year != "2025" {
		t.Fatalf("gdp = %+v", gdp)
	}
	if c.Indicators[1].Value != nil {
		t.Fatalf("inflation should be empty: %+v", c.Indicators[1])
	}
	if c.Indicators[2].Value != nil {
		t.Fatalf("failed source should be empty: %+v", c.Indicators[2])
	}

	// Cached: no more calls.
	n := atomic.LoadInt32(&calls)
	if _, err := s.Country(context.Background(), "COD"); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&calls) != n {
		t.Fatal("second call should come from the cache")
	}
}

func TestUnknownCountry(t *testing.T) {
	if _, err := New().Country(context.Background(), "XXX"); err != ErrUnknown {
		t.Fatalf("err = %v", err)
	}
}

func TestList(t *testing.T) {
	list := New().List()
	if len(list) != len(countries) || list[0].Name > list[1].Name {
		t.Fatalf("list = %+v", list[:2])
	}
}
