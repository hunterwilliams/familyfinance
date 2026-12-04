package bot

import (
	"time"

	"github.com/hunterwilliams/familyfinance/internal/ai"
	"github.com/hunterwilliams/familyfinance/internal/domain/nanny"
)

type ParseHints struct {
	PendingExpense bool
	NannyRefs      []nanny.Ref
	PaidHolidays   []nanny.CalendarHoliday
	Now            time.Time
}

// ParseDeterministic returns a high-confidence intent without calling the model.
func ParseDeterministic(text string, h ParseHints) (ai.Intent, bool) {
	lx := LexMessage(text)
	if h.PendingExpense && lx.PaidFromFollowup && lx.PaidFrom != "" && !lx.HasAmount {
		return ai.Intent{Kind: "amend_funding", PaidFrom: lx.PaidFrom}, true
	}
	if exp, ok := parseExpenseMessage(text); ok {
		return exp, true
	}
	if lx.HasAmount && lx.Item != "" && lx.SpendVerb && !lx.Question {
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
