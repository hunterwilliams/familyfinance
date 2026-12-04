package bot

import (
	"regexp"
	"strconv"
	"strings"
)

type Lex struct {
	Raw              string
	Lower            string
	Amount           float64
	HasAmount        bool
	Item             string
	PaidFrom         string
	PaidFromFollowup bool
	Question         bool
	SpendVerb        bool
	NannyCue         bool
}

var clockSuffixRe = regexp.MustCompile(`(?i)^\s*(?:a\.?m\.?|p\.?m\.?)\b`)
var amountTokenRe = regexp.MustCompile(`(?i)(?:฿\s*)?([0-9]{1,3}(?:,[0-9]{3})+|[0-9]+)(?:\.[0-9]+)?`)
var onForRe = regexp.MustCompile(`(?i)\b(?:on|for)\s+(.+)$`)
var addVerbRe = regexp.MustCompile(`(?i)\b(?:add|added|log|logged|record)\b`)

func LexMessage(text string) Lex {
	raw := strings.TrimSpace(text)
	lx := Lex{Raw: raw, Lower: strings.ToLower(raw)}
	lx.Question = looksLikeQuestion(raw)
	lx.SpendVerb = strings.Contains(lx.Lower, "spent") || strings.Contains(lx.Lower, "spend") ||
		strings.Contains(lx.Lower, "bought") || hasPaidAmount(lx.Lower) || addVerbRe.MatchString(lx.Lower)
	lx.NannyCue = strings.Contains(lx.Lower, "nanny") || strings.Contains(lx.Lower, "babysitter") ||
		strings.Contains(lx.Lower, "caregiver") || strings.Contains(lx.Lower, "hour") ||
		strings.Contains(lx.Lower, "worked")

	if phrase, ok := parsePaidFromFollowup(raw); ok {
		lx.PaidFromFollowup = true
		lx.PaidFrom = phrase
	}

	if exp, ok := parseExpenseMessage(raw); ok {
		lx.Item = exp.Description
		lx.Amount = exp.AmountTHB
		lx.HasAmount = true
		if exp.PaidFrom != "" {
			lx.PaidFrom = exp.PaidFrom
		}
		return lx
	}

	if amt, ok := firstAmount(raw); ok {
		lx.Amount = amt
		lx.HasAmount = true
	}
	if m := onForRe.FindStringSubmatch(raw); len(m) == 2 {
		desc, paid := splitInlinePaidFrom(m[1])
		lx.Item = desc
		if paid != "" && lx.PaidFrom == "" {
			lx.PaidFrom = paid
		}
	}
	return lx
}

func hasPaidAmount(lower string) bool {
	return strings.Contains(lower, "paid ") && !strings.Contains(lower, "paid from") &&
		!strings.Contains(lower, "paid with") && !strings.Contains(lower, "paid using")
}

func firstAmount(text string) (float64, bool) {
	locs := amountTokenRe.FindAllStringSubmatchIndex(text, -1)
	for _, loc := range locs {
		num := text[loc[2]:loc[3]]
		rest := text[loc[1]:]
		if clockSuffixRe.MatchString(rest) {
			continue
		}
		amt, err := strconv.ParseFloat(strings.ReplaceAll(num, ",", ""), 64)
		if err != nil || amt <= 0 {
			continue
		}
		return amt, true
	}
	return 0, false
}
