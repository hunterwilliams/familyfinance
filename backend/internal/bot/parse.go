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

func parseNannyHoursQuery(text string, refs []nanny.Ref) (ai.Intent, bool) {
	if !looksLikeQuestion(text) {
		return ai.Intent{}, false
	}
	lower := strings.ToLower(text)
	if !strings.Contains(lower, "hour") && !strings.Contains(lower, "worked") && !strings.Contains(lower, "extra") {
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
	if name == "" && !strings.Contains(lower, "nanny") && !strings.Contains(lower, "hour") {
		return ai.Intent{}, false
	}
	return ai.Intent{Kind: "query_nanny_hours", Caregiver: name}, true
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
