package money

import (
	"strconv"
	"strings"
)

// Interest on a loan between people: a percent of the amount or a fixed
// amount, added once (not per year). Value is basis points for "percent"
// (550 = 5.5%) and cents for "fixed". The zero value means no interest.
type Interest struct {
	Kind  string `json:"kind"` // "", "percent", "fixed"
	Value int64  `json:"value"`
}

func (i Interest) None() bool { return i.Kind == "" }

// Cents is the interest owed on principal.
func (i Interest) Cents(principal int64) int64 {
	switch i.Kind {
	case "percent":
		return (principal*i.Value + 5000) / 10000
	case "fixed":
		return i.Value
	}
	return 0
}

// ParseInterest reads what people type: kind "percent" with "5" or "5,5",
// kind "fixed" with an amount; "" or "none" means no interest.
func ParseInterest(kind, value string) (Interest, error) {
	switch kind {
	case "", "none":
		return Interest{}, nil
	case "percent":
		s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(value), "%"))
		s = strings.Replace(s, ",", ".", 1)
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || f <= 0 || f > 100 || len(s) > 6 {
			return Interest{}, invalid("Enter an interest rate between 0.01 and 100%%.")
		}
		return Interest{Kind: "percent", Value: int64(f*100 + 0.5)}, nil
	case "fixed":
		c, err := ParseAmount(value)
		if err != nil {
			return Interest{}, invalid("Enter the interest as an amount, like 20 or 20.50.")
		}
		return Interest{Kind: "fixed", Value: c}, nil
	}
	return Interest{}, invalid("Choose percent or a fixed amount for the interest.")
}
