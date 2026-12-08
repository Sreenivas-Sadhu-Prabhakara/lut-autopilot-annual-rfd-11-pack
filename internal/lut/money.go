package lut

import (
	"fmt"
	"strconv"
	"strings"
)

// Money is whole paise. Rates are basis points (1 % = 100 bp). No float ever
// touches an amount.
type Money int64

// maxRupees keeps every product of an amount and a rate well inside int64.
const maxRupees = 1_000_000_000_000 // ₹1 lakh crore

// ParseRupees reads an amount in rupees such as 1,25,000.50 or ₹ 4500. At
// most two decimal places; negatives are refused.
func ParseRupees(raw string) (Money, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "₹")
	s = strings.TrimPrefix(strings.TrimSpace(s), "Rs.")
	s = strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(s), ",", ""), " ", "")
	whole, frac, err := splitDecimal(s, 2)
	if err != nil {
		return 0, fmt.Errorf("%q is not an amount in rupees: %w", raw, err)
	}
	if whole > maxRupees {
		return 0, fmt.Errorf("%q is larger than this tool will price", raw)
	}
	return Money(whole*100 + frac), nil
}

// ParseRatePercent reads a percentage with up to two decimals, as basis points.
func ParseRatePercent(raw string) (int64, error) {
	s := strings.TrimSuffix(strings.TrimSpace(raw), "%")
	whole, frac, err := splitDecimal(strings.TrimSpace(s), 2)
	if err != nil {
		return 0, fmt.Errorf("%q is not a rate in per cent: %w", raw, err)
	}
	bp := whole*100 + frac
	if bp > 10000 {
		return 0, fmt.Errorf("%q is more than 100 per cent", raw)
	}
	return bp, nil
}

// splitDecimal parses an unsigned decimal into its whole part and a fraction
// scaled to places digits.
func splitDecimal(s string, places int) (whole, frac int64, err error) {
	if s == "" {
		return 0, 0, fmt.Errorf("it is empty")
	}
	intPart, fracPart, _ := strings.Cut(s, ".")
	if intPart == "" {
		intPart = "0"
	}
	if len(fracPart) > places {
		return 0, 0, fmt.Errorf("more than %d decimal places", places)
	}
	for _, part := range []string{intPart, fracPart} {
		for _, c := range part {
			if c < '0' || c > '9' {
				return 0, 0, fmt.Errorf("only digits, commas and one decimal point are allowed")
			}
		}
	}
	if len(intPart) > 15 {
		return 0, 0, fmt.Errorf("too many digits")
	}
	whole, _ = strconv.ParseInt(intPart, 10, 64)
	if fracPart != "" {
		fracPart += strings.Repeat("0", places-len(fracPart))
		frac, _ = strconv.ParseInt(fracPart, 10, 64)
	}
	return whole, frac, nil
}

// ApplyRate is amount × rate, rounded half up to the paisa.
func ApplyRate(amount Money, bp int64) Money {
	return Money((int64(amount)*bp + 5000) / 10000)
}

// String writes the amount with Indian digit grouping: ₹12,34,567.89.
func (m Money) String() string {
	sign := ""
	v := int64(m)
	if v < 0 {
		sign, v = "-", -v
	}
	digits := strconv.FormatInt(v/100, 10)
	if len(digits) > 3 {
		head, tail := digits[:len(digits)-3], digits[len(digits)-3:]
		var groups []string
		for len(head) > 2 {
			groups = append([]string{head[len(head)-2:]}, groups...)
			head = head[:len(head)-2]
		}
		if head != "" {
			groups = append([]string{head}, groups...)
		}
		digits = strings.Join(groups, ",") + "," + tail
	}
	return fmt.Sprintf("%s₹%s.%02d", sign, digits, v%100)
}

// FormatRate writes basis points as a percentage: 1800 → 18%, 25 → 0.25%.
func FormatRate(bp int64) string {
	s := fmt.Sprintf("%d.%02d", bp/100, bp%100)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s + "%"
}
