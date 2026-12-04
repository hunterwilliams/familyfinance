package bot

import (
	"regexp"
	"strings"
	"time"

	"github.com/hunterwilliams/familyfinance/internal/ai"
	"github.com/hunterwilliams/familyfinance/internal/domain/nanny"
)

var hoursWhoRe = regexp.MustCompile(`(?i)\b(?:has|have|did|for)\s+([a-z][a-z'-]+)`)

type ParseHints struct {
	PendingExpense bool
	NannyRefs      []nanny.Ref
	PaidHolidays   []nanny.CalendarHoliday
	Now            time.Time
}

// ParseDeterministic returns a high-confidence intent without calling the model.
func ParseDeterministic(text string, h ParseHints) (ai.Intent, bool) {
	if looksLikePayOptionsQuery(text) {
		return ai.Intent{Kind: "query_pay_options"}, true
	}
	lx := LexMessage(text)
	if h.PendingExpense && lx.PaidFrom != "" && (lx.PaidFromFollowup || lx.Item == "") {
		return ai.Intent{Kind: "amend_funding", PaidFrom: lx.PaidFrom}, true
	}
	if exp, ok := parseExpenseMessage(text); ok {
		return exp, true
	}
	if q, ok := parseHouseholdQuery(text); ok {
		return q, true
	}
	if q, ok := parseNannyHoursQuery(text, h.NannyRefs); ok {
		return q, true
	}
	if lx.HasAmount && lx.Item != "" && !lx.Question {
		return ai.Intent{
			Kind:        "add_expense",
			AmountTHB:   lx.Amount,
			Description: lx.Item,
			PaidFrom:    lx.PaidFrom,
			IsJoint:     true,
		}, true
	}
	if !lx.Question {
		if hours, ok := nanny.ParseHoursMessage(text, h.NannyRefs, h.PaidHolidays, h.Now); ok {
			return hoursIntent(hours), true
		}
	}
	return ai.Intent{}, false
}

func isQueryKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "query_nanny_hours", "query_contributions", "query_spend", "query_recent_expenses",
		"query_balance", "query_savings", "query_pay_options", "help":
		return true
	default:
		return false
	}
}

func parseHouseholdQuery(text string) (ai.Intent, bool) {
	lx := LexMessage(text)
	if lx.HasAmount && lx.SpendVerb && !lx.Question {
		return ai.Intent{}, false
	}
	lower := strings.ToLower(strings.TrimSpace(text))
	ask := lx.Question || strings.Contains(text, "?") ||
		strings.Contains(lower, "this month") || strings.Contains(lower, "last month") ||
		strings.HasPrefix(lower, "expenses") || strings.HasPrefix(lower, "recent")
	if !ask {
		return ai.Intent{}, false
	}
	if strings.Contains(lower, "saving") {
		return ai.Intent{Kind: "query_savings"}, true
	}
	if strings.Contains(lower, "balance") {
		return ai.Intent{Kind: "query_balance"}, true
	}
	if strings.Contains(lower, "contrib") || strings.Contains(lower, "need to add") || strings.Contains(lower, "still owe") {
		return ai.Intent{Kind: "query_contributions"}, true
	}
	if (strings.Contains(lower, "recent") || strings.Contains(lower, "last few") || strings.Contains(lower, "latest")) &&
		(strings.Contains(lower, "expense") || strings.Contains(lower, "spend")) {
		return ai.Intent{Kind: "query_recent_expenses"}, true
	}
	if strings.Contains(lower, "expense") || strings.Contains(lower, "spend") {
		return ai.Intent{Kind: "query_spend"}, true
	}
	return ai.Intent{}, false
}

func lastNannyHoursCue(lower string) bool {
	if strings.Contains(lower, "last month") {
		return false
	}
	return strings.Contains(lower, "last recorded") || strings.Contains(lower, "last logged") ||
		strings.Contains(lower, "most recent") || strings.Contains(lower, "latest") ||
		(strings.Contains(lower, "last") && (strings.Contains(lower, "recorded") || strings.Contains(lower, "logged") ||
			strings.Contains(lower, "entry") || strings.Contains(lower, "shift") || strings.Contains(lower, "time")))
}

func parseNannyHoursQuery(text string, refs []nanny.Ref) (ai.Intent, bool) {
	lower := strings.ToLower(text)
	last := lastNannyHoursCue(lower)
	if !looksLikeQuestion(text) && !last {
		return ai.Intent{}, false
	}
	if !strings.Contains(lower, "hour") && !strings.Contains(lower, "worked") && !strings.Contains(lower, "extra") && !last {
		return ai.Intent{}, false
	}
	name := ""
	best := 0
	for _, r := range refs {
		n := strings.ToLower(strings.TrimSpace(r.Name))
		if n != "" && strings.Contains(lower, n) && len(n) > best {
			name = r.Name
			best = len(n)
		}
	}
	if name == "" {
		if m := hoursWhoRe.FindStringSubmatch(lower); len(m) == 2 {
			w := m[1]
			switch w {
			case "the", "this", "she", "he", "they", "we", "our", "nanny", "month", "extra", "hours", "any":
			default:
				name = w
			}
		}
	}
	if name == "" && !strings.Contains(lower, "nanny") && !strings.Contains(lower, "hour") && !last {
		return ai.Intent{}, false
	}
	in := ai.Intent{Kind: "query_nanny_hours", Caregiver: name}
	if last {
		in.Scope = "last"
	}
	return in, true
}

func hoursIntent(hours nanny.HoursIntent) ai.Intent {
	kind := "nanny_hours"
	switch hours.Kind {
	case nanny.KindHoliday, nanny.KindPaidHoliday:
		kind = "nanny_holiday"
	case nanny.KindWorkedHoliday:
		kind = "nanny_worked_holiday"
	}
	return ai.Intent{
		Kind:      kind,
		Caregiver: hours.CaregiverName,
		Date:      hours.Date,
		StartTime: hours.StartTime,
		EndTime:   hours.EndTime,
		Hours:     hours.Hours,
	}
}

func (lx Lex) ToolHints(pendingExpense bool) ai.ToolHints {
	return ai.ToolHints{
		PendingExpense: pendingExpense,
		HasAmount:      lx.HasAmount,
		Question:       lx.Question,
		PaidFromPhrase: lx.PaidFrom,
		NannyCue:       lx.NannyCue,
	}
}
