package contribution

import "time"

const (
	KindCash = "cash"
	KindDebt = "debt"
)

type MemberConfig struct {
	ID       string
	Override *int64
}

type Line struct {
	MemberID     string
	Kind         string
	AmountSatang int64
	Month        time.Time
}

type MonthTarget struct {
	MemberID     string
	Month        time.Time
	AmountSatang int64
}

type MemberRow struct {
	MemberID            string
	DesiredSatang       int64
	FallbackSatang      int64
	UsesMonthTarget     bool
	UsesDefault         bool
	CashSatang          int64
	DebtSatang          int64
	AppliedCreditSatang int64
	OutstandingSatang   int64
	OverpaidSatang      int64
	OverallCash         int64
	OverallDebt         int64
	OverallDesired      int64
	OverallOutstanding  int64
}

type MonthSummary struct {
	Month             time.Time
	DesiredSatang     int64
	CashSatang        int64
	DebtSatang        int64
	OutstandingSatang int64
}

type Input struct {
	Members       []MemberConfig
	DefaultSatang int64
	StartMonth    time.Time
	ViewMonth     time.Time
	NowMonth      time.Time
	Lines         []Line
	Targets       []MonthTarget
}

func FirstOfMonth(t time.Time) time.Time {
	y, m, _ := t.Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
}

func MonthsInclusive(start, end time.Time) []time.Time {
	start = FirstOfMonth(start)
	end = FirstOfMonth(end)
	if end.Before(start) {
		return nil
	}
	var out []time.Time
	for t := start; !t.After(end); t = t.AddDate(0, 1, 0) {
		out = append(out, t)
	}
	return out
}

func Fallback(defaultAmt int64, memberOverride *int64) int64 {
	if memberOverride != nil {
		return *memberOverride
	}
	return defaultAmt
}

func Resolve(defaultAmt int64, memberOverride *int64, monthAmt *int64) (desired int64, usesMonth, usesHouseholdDefault bool) {
	if monthAmt != nil {
		return *monthAmt, true, false
	}
	if memberOverride != nil {
		return *memberOverride, false, false
	}
	return defaultAmt, false, true
}

func Outstanding(desired, cash, debt int64) (outstanding, overpaid int64) {
	fulfilled := cash + debt
	if fulfilled >= desired {
		return 0, fulfilled - desired
	}
	return desired - fulfilled, 0
}

func TargetFor(targets []MonthTarget, memberID string, month time.Time) *int64 {
	m := FirstOfMonth(month)
	for _, t := range targets {
		if t.MemberID == memberID && FirstOfMonth(t.Month).Equal(m) {
			v := t.AmountSatang
			return &v
		}
	}
	return nil
}

type monthResult struct {
	Month       time.Time
	Desired     int64
	Cash        int64
	Debt        int64
	CreditIn    int64
	Outstanding int64
	Overpaid    int64
}

func window(in Input) (start, view, end time.Time, months []time.Time) {
	now := FirstOfMonth(in.NowMonth)
	start = FirstOfMonth(in.StartMonth)
	if in.StartMonth.IsZero() {
		start = now
	}
	view = FirstOfMonth(in.ViewMonth)
	end = now
	if view.After(end) {
		end = view
	}
	return start, view, end, MonthsInclusive(start, end)
}

func ApplyMonth(desired, cash, debt, creditIn int64) (outstanding, overpaid, creditOut int64) {
	available := cash + debt + creditIn
	if available >= desired {
		over := available - desired
		return 0, over, over
	}
	return desired - available, 0, 0
}

func memberSeries(m MemberConfig, in Input, months []time.Time) []monthResult {
	var carry int64
	out := make([]monthResult, 0, len(months))
	for _, mo := range months {
		desired, _, _ := Resolve(in.DefaultSatang, m.Override, TargetFor(in.Targets, m.ID, mo))
		cash, debt := monthTotals(in.Lines, m.ID, mo)
		ost, over, next := ApplyMonth(desired, cash, debt, carry)
		out = append(out, monthResult{
			Month:       mo,
			Desired:     desired,
			Cash:        cash,
			Debt:        debt,
			CreditIn:    carry,
			Outstanding: ost,
			Overpaid:    over,
		})
		carry = next
	}
	return out
}

func Build(in Input) []MemberRow {
	_, view, _, months := window(in)
	rows := make([]MemberRow, 0, len(in.Members))
	for _, m := range in.Members {
		fallback := Fallback(in.DefaultSatang, m.Override)
		desired, usesMonth, usesHousehold := Resolve(in.DefaultSatang, m.Override, TargetFor(in.Targets, m.ID, view))
		series := memberSeries(m, in, months)
		var oCash, oDebt, oDesired, oOut int64
		viewRes := monthResult{Desired: desired}
		viewRes.Cash, viewRes.Debt = monthTotals(in.Lines, m.ID, view)
		viewRes.Outstanding, viewRes.Overpaid = Outstanding(desired, viewRes.Cash, viewRes.Debt)
		for _, s := range series {
			oCash += s.Cash
			oDebt += s.Debt
			oDesired += s.Desired
			oOut += s.Outstanding
			if s.Month.Equal(view) {
				viewRes = s
			}
		}

		rows = append(rows, MemberRow{
			MemberID:            m.ID,
			DesiredSatang:       viewRes.Desired,
			FallbackSatang:      fallback,
			UsesMonthTarget:     usesMonth,
			UsesDefault:         usesHousehold,
			CashSatang:          viewRes.Cash,
			DebtSatang:          viewRes.Debt,
			AppliedCreditSatang: viewRes.CreditIn,
			OutstandingSatang:   viewRes.Outstanding,
			OverpaidSatang:      viewRes.Overpaid,
			OverallCash:         oCash,
			OverallDebt:         oDebt,
			OverallDesired:      oDesired,
			OverallOutstanding:  oOut,
		})
	}
	return rows
}

func monthSummaries(in Input, months []time.Time) []MonthSummary {
	perMember := make([][]monthResult, len(in.Members))
	for i, m := range in.Members {
		perMember[i] = memberSeries(m, in, months)
	}
	out := make([]MonthSummary, 0, len(months))
	for i, mo := range months {
		var desired, cash, debt, remaining int64
		for _, series := range perMember {
			if i >= len(series) {
				continue
			}
			s := series[i]
			desired += s.Desired
			cash += s.Cash
			debt += s.Debt
			remaining += s.Outstanding
		}
		out = append(out, MonthSummary{
			Month:             mo,
			DesiredSatang:     desired,
			CashSatang:        cash,
			DebtSatang:        debt,
			OutstandingSatang: remaining,
		})
	}
	return out
}

func History(in Input) []MonthSummary {
	start, view, _, months := window(in)
	out := monthSummaries(in, months)
	if !view.Before(start) {
		return out
	}
	head := monthSummaries(in, []time.Time{view})
	return append(head, out...)
}

func monthTotals(lines []Line, memberID string, month time.Time) (cash, debt int64) {
	m := FirstOfMonth(month)
	for _, l := range lines {
		if l.MemberID != memberID {
			continue
		}
		if !FirstOfMonth(l.Month).Equal(m) {
			continue
		}
		if l.Kind == KindDebt {
			debt += l.AmountSatang
		} else {
			cash += l.AmountSatang
		}
	}
	return
}
