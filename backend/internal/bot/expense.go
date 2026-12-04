package bot

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/hunterwilliams/familyfinance/internal/ai"
	"github.com/hunterwilliams/familyfinance/internal/domain/tz"
)

var expenseRe = regexp.MustCompile(`(?i)^\s*(?:i(?:['’]?ve)?\s+|we\s+|i\s+)?(?:just\s+)?(?:spent|spend|paid|bought|add|added|log|logged|record)\s+(?:thb\s*|฿\s*)?([0-9][0-9,]*(?:\.[0-9]+)?)\s*(?:thb|baht|฿)?(?:\s+(?:on|for)\s+|\s+)(.+?)\s*$`)
var inlinePaidFromRe = regexp.MustCompile(`(?i)\s+(?:paid\s+)?(?:from|with|using|via)\s+`)
var paidFromFollowRe = regexp.MustCompile(`(?i)^\s*(?:paid\s+(?:from|with|using|via)|from|using|via)\s+(.+?)\s*$`)
var anywherePaidFromRe = regexp.MustCompile(`(?i)(?:^|\s)(?:paid\s+)?(?:from|with|using|via)\s+`)
var amountOnlyRe = regexp.MustCompile(`(?i)^\s*(?:thb\s*|฿\s*)?[0-9][0-9,]*(?:\.[0-9]+)?\s*(?:thb|baht|฿)?\s*$`)
var negatedFamilyRe = regexp.MustCompile(`(?i)\bnot\b[\s,]+(?:from\s+)?(?:the\s+)?(?:family|joint|household)(?:\s+checking)?`)

func parseExpenseMessage(text string) (ai.Intent, bool) {
	m := expenseRe.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return ai.Intent{}, false
	}
	amt, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
	if err != nil || amt <= 0 {
		return ai.Intent{}, false
	}
	desc := strings.TrimSpace(m[2])
	if desc == "" {
		return ai.Intent{}, false
	}
	if looksLikeQuestion(text) {
		return ai.Intent{}, false
	}
	item, from := splitInlinePaidFrom(desc)
	return ai.Intent{
		Kind:        "add_expense",
		AmountTHB:   amt,
		Description: item,
		PaidFrom:    from,
		IsJoint:     true,
	}, true
}

func splitInlinePaidFrom(desc string) (item, paidFrom string) {
	desc = strings.TrimSpace(desc)
	loc := inlinePaidFromRe.FindStringIndex(desc)
	if loc == nil {
		return desc, ""
	}
	item = strings.TrimSpace(desc[:loc[0]])
	paidFrom = strings.TrimSpace(desc[loc[1]:])
	if !looksLikeFundingPhrase(paidFrom) {
		return desc, ""
	}
	if item == "" {
		return desc, ""
	}
	return item, paidFrom
}

func parsePaidFromFollowup(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if m := paidFromFollowRe.FindStringSubmatch(text); m != nil {
		phrase := strings.TrimSpace(m[1])
		if phrase != "" {
			return phrase, true
		}
	}
	if loc := anywherePaidFromRe.FindStringIndex(text); loc != nil {
		before := strings.TrimSpace(text[:loc[0]])
		phrase := strings.TrimSpace(text[loc[1]:])
		if looksLikeFundingPhrase(phrase) && (before == "" || amountOnlyRe.MatchString(before)) {
			return phrase, true
		}
	}
	if looksLikeFundingPhrase(text) && !expenseRe.MatchString(text) && !amountOnlyRe.MatchString(text) {
		lower := strings.ToLower(text)
		if !strings.Contains(lower, " for ") && !strings.Contains(lower, " on ") {
			return text, true
		}
	}
	return "", false
}

func looksLikeFundingPhrase(s string) bool {
	lower := strings.ToLower(strings.TrimSpace(s))
	if lower == "" {
		return false
	}
	if isSelfFundingPhrase(lower) {
		return true
	}
	for _, k := range []string{"scb", "ktc", "family", "joint", "household", "personal", "checking", "credit"} {
		if strings.Contains(lower, k) {
			return true
		}
	}
	return false
}

func looksLikePayOptionsQuery(text string) bool {
	lower := strings.ToLower(strings.TrimSpace(text))
	if strings.Contains(lower, "payment option") || strings.Contains(lower, "pay option") ||
		strings.Contains(lower, "payment method") || strings.Contains(lower, "pay method") {
		return true
	}
	if strings.Contains(lower, "how can i pay") || strings.Contains(lower, "how do i pay") {
		return true
	}
	hasPay := strings.Contains(lower, "pay") || strings.Contains(lower, "paid from")
	hasWhat := strings.HasPrefix(lower, "what") || strings.Contains(lower, "which") || strings.Contains(lower, "option")
	return hasPay && hasWhat && (strings.Contains(lower, "option") || strings.Contains(lower, "method") || strings.Contains(lower, "account"))
}

func looksLikeQuestion(text string) bool {
	s := strings.ToLower(strings.TrimSpace(text))
	s = strings.TrimPrefix(s, "hey ")
	s = strings.TrimPrefix(s, "please ")
	switch {
	case strings.HasPrefix(s, "what"),
		strings.HasPrefix(s, "whats"),
		strings.HasPrefix(s, "how's"),
		strings.HasPrefix(s, "hows"),
		strings.HasPrefix(s, "how much"),
		strings.HasPrefix(s, "how many"),
		strings.HasPrefix(s, "show "),
		strings.HasPrefix(s, "tell me"),
		strings.HasPrefix(s, "do i"),
		strings.HasPrefix(s, "did we"),
		strings.HasPrefix(s, "did i"):
		return true
	}
	return strings.Contains(s, "?")
}

func looksLikeLoggedExpense(text string, amount float64) bool {
	if amount <= 0 {
		return false
	}
	if looksLikeQuestion(text) {
		return false
	}
	lower := strings.ToLower(text)
	if !strings.Contains(lower, "spent") && !strings.Contains(lower, "spend") && !strings.Contains(lower, "paid") && !strings.Contains(lower, "bought") {
		return false
	}
	return strings.Contains(lower, " on ") || strings.Contains(lower, " for ")
}

func normalizeIntent(in ai.Intent, text string) ai.Intent {
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	if looksLikeLoggedExpense(text, in.AmountTHB) {
		in.Kind = "add_expense"
		if strings.TrimSpace(in.Description) == "" {
			if parsed, ok := parseExpenseMessage(text); ok {
				in.Description = parsed.Description
				in.AmountTHB = parsed.AmountTHB
			}
		}
	}
	if looksLikeQuestion(text) && in.AmountTHB <= 0 {
		switch in.Kind {
		case "nanny_hours", "nanny_holiday", "nanny_worked_holiday":
			in.Kind = "query_nanny_hours"
		case "add_expense":
			in.Kind = "query_spend"
		case "contribute":
			in.Kind = "query_contributions"
		}
	}
	if in.Kind == "add_expense" && in.AmountTHB <= 0 {
		if parsed, ok := parseExpenseMessage(text); ok {
			return parsed
		}
	}
	return in
}

func expenseDate(intentDate string, now time.Time) string {
	s := strings.TrimSpace(intentDate)
	if s == "" {
		return now.Format("2006-01-02")
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		if t.Year() < now.Year()-1 {
			return now.Format("2006-01-02")
		}
		return s
	}
	if t, err := time.Parse("2006-01", s); err == nil {
		if t.Year() < now.Year()-1 {
			return now.Format("2006-01-02")
		}
		if t.Year() == now.Year() && t.Month() == now.Month() {
			return now.Format("2006-01-02")
		}
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, now.Location()).Format("2006-01-02")
	}
	return now.Format("2006-01-02")
}

func queryMonth(in ai.Intent) string {
	return resolveQueryMonth(in, tz.Now())
}

func resolveQueryMonth(in ai.Intent, now time.Time) string {
	raw := strings.TrimSpace(in.Month)
	if raw == "" {
		raw = strings.TrimSpace(in.Date)
	}
	if raw == "" {
		return now.Format("2006-01")
	}
	m := monthFromIntent(raw)
	t, err := time.ParseInLocation("2006-01", m, now.Location())
	if err != nil {
		return now.Format("2006-01")
	}
	oldest := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).AddDate(-1, -1, 0)
	if t.Before(oldest) {
		return now.Format("2006-01")
	}
	return m
}
