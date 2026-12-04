package bot

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hunterwilliams/familyfinance/internal/ai"
	"github.com/hunterwilliams/familyfinance/internal/domain/nanny"
	"github.com/hunterwilliams/familyfinance/internal/domain/tz"
	"github.com/hunterwilliams/familyfinance/internal/models"
	"github.com/hunterwilliams/familyfinance/internal/repository"
	"github.com/hunterwilliams/familyfinance/internal/service"
)

const recentExpenseLimit = 6

func helpMessage() string {
	return "Send a receipt photo, or text like:\n" +
		"- i spent 500 on groceries\n" +
		"- spend 878 on groceries\n" +
		"- then: paid from hunter scb\n" +
		"- spent 350 on 7-Eleven on SCB\n" +
		"- spend 878 on groceries paid from hunter scb\n" +
		"- nanny come early tomorrow at 7am\n" +
		"- nanny holiday tomorrow\n" +
		"- nanny working tomorrow\n" +
		"- extra hours for Nok this month\n" +
		"- last recorded work hours for the nanny?\n" +
		"- what are my contributions / what do I need to add\n" +
		"- what's the spend this month\n" +
		"- recent expenses\n" +
		"- family checking balance\n" +
		"- what payment options do I have\n" +
		"- savings goals\n" +
		"- /pay family or /pay personal (your default)\n" +
		"- /contrib 5000 (cash this month)\n" +
		"- /contrib debt 5000\n" +
		"- /due (what you still owe)\n" +
		"Reply yes/no to confirm."
}

func monthFromIntent(date string) string {
	date = strings.TrimSpace(date)
	if date == "" {
		return tz.Month()
	}
	if t, err := time.Parse("2006-01-02", date); err == nil {
		return t.Format("2006-01")
	}
	if _, err := time.Parse("2006-01", date); err == nil {
		return date
	}
	return tz.Month()
}

func (r *Router) handleQuery(ctx context.Context, ident *models.LineIdentity, intent ai.Intent) (string, error) {
	month := queryMonth(intent)
	switch intent.Kind {
	case "query_nanny_hours":
		if strings.EqualFold(strings.TrimSpace(intent.Scope), "last") {
			return r.queryLastNannyHours(ctx, intent.Caregiver)
		}
		return r.queryNannyHours(ctx, month, intent.Caregiver)
	case "query_contributions":
		return r.queryContributions(ctx, ident, month, intent.Scope)
	case "query_spend":
		return r.querySpend(ctx, month)
	case "query_recent_expenses":
		return r.queryRecentExpenses(ctx, month)
	case "query_balance":
		return r.queryBalance(ctx)
	case "query_savings":
		return r.querySavings(ctx)
	case "query_pay_options":
		return r.queryPayOptions(ctx, ident)
	default:
		return "I didn't understand. Send a receipt photo or describe an expense. Reply help for examples.", nil
	}
}

func (r *Router) queryLastNannyHours(ctx context.Context, caregiverName string) (string, error) {
	cgs, err := r.Svc.ListCaregivers(ctx)
	if err != nil {
		return "", err
	}
	if len(cgs) == 0 {
		return "No nannies yet. Add them on the Nanny page.", nil
	}
	selected := caregiversForHoursQuery(caregiverName, cgs)
	if selected == nil {
		return fmt.Sprintf("No nanny named %s. Check the name on the Nanny page.", strings.TrimSpace(caregiverName)), nil
	}
	entries, err := r.Svc.LatestHourEntries(ctx, 40)
	if err != nil {
		return "", err
	}
	return formatLastNannyHours(selected, entries), nil
}

func (r *Router) queryNannyHours(ctx context.Context, month, caregiverName string) (string, error) {
	cgs, err := r.Svc.ListCaregivers(ctx)
	if err != nil {
		return "", err
	}
	if len(cgs) == 0 {
		return "No nannies yet. Add them on the Nanny page.", nil
	}
	entries, err := r.Svc.ListHourEntries(ctx, month)
	if err != nil {
		return "", err
	}
	selected := caregiversForHoursQuery(caregiverName, cgs)
	if selected == nil {
		return fmt.Sprintf("No nanny named %s. Check the name on the Nanny page.", strings.TrimSpace(caregiverName)), nil
	}
	return formatNannyHours(month, selected, entries), nil
}

func caregiversForHoursQuery(name string, cgs []models.Caregiver) []models.Caregiver {
	n := strings.TrimSpace(strings.ToLower(name))
	if n == "" || n == "all" || n == "everyone" {
		return cgs
	}
	if n == "nanny" || n == "the nanny" {
		return cgs
	}
	if cg := pickCaregiver(name, cgs); cg != nil {
		return []models.Caregiver{*cg}
	}
	return nil
}

type nannyHourTotal struct {
	Caregiver  models.Caregiver
	Extra      float64
	Holiday    float64
	Net        float64
	CostSatang int64
}

func nannyTotals(cg models.Caregiver, entries []models.CaregiverHourEntry) nannyHourTotal {
	t := nannyHourTotal{Caregiver: cg}
	for _, e := range entries {
		if e.CaregiverID != cg.ID {
			continue
		}
		if e.Hours > 0 {
			t.Extra += e.Hours
		} else if e.Hours < 0 {
			t.Holiday += e.Hours
		}
	}
	t.Net = t.Extra + t.Holiday
	t.CostSatang = nanny.CostSatang(t.Net, cg.HourlyRateSatang)
	return t
}

func formatNannyHours(month string, cgs []models.Caregiver, entries []models.CaregiverHourEntry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Nanny extra hours %s:", month)
	for _, cg := range cgs {
		t := nannyTotals(cg, entries)
		fmt.Fprintf(&b, "\n%s: extra %.2fh, holiday %.2fh, net %.2fh, THB %s",
			cg.Name, t.Extra, t.Holiday, t.Net, formatSatangTHB(t.CostSatang))
	}
	return b.String()
}

func formatLastNannyHours(cgs []models.Caregiver, entries []models.CaregiverHourEntry) string {
	var b strings.Builder
	b.WriteString("Last recorded nanny hours:")
	any := false
	for _, cg := range cgs {
		var hit *models.CaregiverHourEntry
		for i := range entries {
			if entries[i].CaregiverID == cg.ID {
				e := entries[i]
				hit = &e
				break
			}
		}
		if hit == nil {
			fmt.Fprintf(&b, "\n%s: nothing logged yet.", cg.Name)
			continue
		}
		any = true
		kind := strings.TrimSpace(hit.Kind)
		if kind == "" {
			kind = "extra"
		}
		when := hit.WorkDate.Format("2006-01-02")
		shift := ""
		if hit.StartTime != nil && hit.EndTime != nil && strings.TrimSpace(*hit.StartTime) != "" && strings.TrimSpace(*hit.EndTime) != "" {
			shift = fmt.Sprintf(" %s–%s", strings.TrimSpace(*hit.StartTime), strings.TrimSpace(*hit.EndTime))
		}
		note := strings.TrimSpace(hit.Note)
		if note != "" {
			note = " (" + note + ")"
		}
		fmt.Fprintf(&b, "\n%s: %s%s, %s %.2fh%s", cg.Name, when, shift, kind, hit.Hours, note)
	}
	if !any && len(cgs) == 0 {
		return "No hour entries logged yet."
	}
	return b.String()
}

func (r *Router) queryContributions(ctx context.Context, ident *models.LineIdentity, month, scope string) (string, error) {
	scope = strings.ToLower(strings.TrimSpace(scope))
	if scope != "all" {
		scope = "me"
	}
	if scope == "me" {
		member, err := r.linkedMember(ctx, ident)
		if err != nil {
			return "", err
		}
		if member == nil {
			return "I don't know who you are yet. Reply with /iam first.", nil
		}
		return r.contribStatus(ctx, member, month)
	}
	members, err := r.Svc.ListMembers(ctx)
	if err != nil {
		return "", err
	}
	report, err := r.Svc.ContributionReport(ctx, month)
	if err != nil {
		return "", err
	}
	return formatContribAll(members, month, report), nil
}

func formatContribMe(member *models.Member, month string, report service.ContributionReport) string {
	if member == nil {
		return "I don't know who you are yet. Reply with /iam first."
	}
	for _, row := range report.Members {
		if row.MemberID != member.ID.String() {
			continue
		}
		return fmt.Sprintf(
			"%s %s: remaining THB %s (cash THB %s, via debt THB %s). Overall outstanding THB %s. Record with /contrib 5000 or /contrib debt 5000.",
			member.Name,
			month,
			formatSatangTHB(row.OutstandingSatang),
			formatSatangTHB(row.CashSatang),
			formatSatangTHB(row.DebtSatang),
			formatSatangTHB(row.OverallOutstanding),
		)
	}
	return fmt.Sprintf("No contribution target for %s this month. Set one on the Contributions page.", member.Name)
}

func formatContribAll(members []models.Member, month string, report service.ContributionReport) string {
	names := map[string]string{}
	for _, m := range members {
		names[m.ID.String()] = m.Name
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Contributions %s:", month)
	if len(report.Members) == 0 {
		b.WriteString("\nNo contribution targets this month.")
		return b.String()
	}
	for _, row := range report.Members {
		name := names[row.MemberID]
		if name == "" {
			name = "Member"
		}
		fmt.Fprintf(&b, "\n%s: remaining THB %s (cash THB %s, via debt THB %s)",
			name,
			formatSatangTHB(row.OutstandingSatang),
			formatSatangTHB(row.CashSatang),
			formatSatangTHB(row.DebtSatang),
		)
	}
	fmt.Fprintf(&b, "\nHousehold outstanding THB %s.", formatSatangTHB(report.OverallOutstanding))
	return b.String()
}

func (r *Router) querySpend(ctx context.Context, month string) (string, error) {
	txns, err := r.Svc.ListTransactions(ctx)
	if err != nil {
		return "", err
	}
	return formatSpend(month, jointInMonth(txns, month)), nil
}

func (r *Router) queryRecentExpenses(ctx context.Context, month string) (string, error) {
	txns, err := r.Svc.ListTransactions(ctx)
	if err != nil {
		return "", err
	}
	return formatRecent(month, jointInMonth(txns, month), recentExpenseLimit), nil
}

func jointInMonth(txns []models.Transaction, month string) []models.Transaction {
	start, err := repository.ParseMonth(month)
	if err != nil {
		return nil
	}
	end := start.AddDate(0, 1, 0)
	var out []models.Transaction
	for _, t := range txns {
		if !t.IsJoint {
			continue
		}
		d := t.TransactionDate
		if d.Before(start) || !d.Before(end) {
			continue
		}
		out = append(out, t)
	}
	return out
}

func formatSpend(month string, joint []models.Transaction) string {
	var total int64
	for _, t := range joint {
		total += t.AmountSatang
	}
	return fmt.Sprintf("Family spend %s: THB %s (%d expenses).", month, formatSatangTHB(total), len(joint))
}

func formatRecent(month string, joint []models.Transaction, limit int) string {
	if len(joint) == 0 {
		return fmt.Sprintf("No family expenses in %s.", month)
	}
	sorted := append([]models.Transaction(nil), joint...)
	sort.Slice(sorted, func(i, j int) bool {
		if !sorted[i].TransactionDate.Equal(sorted[j].TransactionDate) {
			return sorted[i].TransactionDate.After(sorted[j].TransactionDate)
		}
		return sorted[i].CreatedAt.After(sorted[j].CreatedAt)
	})
	if limit > 0 && len(sorted) > limit {
		sorted = sorted[:limit]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Recent family expenses %s:", month)
	for _, t := range sorted {
		desc := strings.TrimSpace(t.Description)
		if desc == "" {
			desc = "(no description)"
		}
		fmt.Fprintf(&b, "\n%s  THB %s  %s", t.TransactionDate.Format("2006-01-02"), formatSatangTHB(t.AmountSatang), desc)
	}
	return b.String()
}

func (r *Router) queryPayOptions(ctx context.Context, ident *models.LineIdentity) (string, error) {
	if ident == nil {
		ident = &models.LineIdentity{}
	}
	member, _ := r.linkedMember(ctx, ident)
	members, err := r.Svc.ListMembers(ctx)
	if err != nil {
		return "", err
	}
	accounts, err := r.Svc.ListAccounts(ctx)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("Payment options for a family expense:")
	b.WriteString("\n- family checking (joint SCB) — no reimbursement. Say: paid from family checking")
	b.WriteString("\n- family credit (KTC). Say: paid from family credit")
	b.WriteString("\n- you paid, SCB reimburses you. Say: paid from me")
	for _, a := range accounts {
		if a.Type != models.AccountPersonal {
			continue
		}
		label := strings.TrimSpace(a.Institution)
		if label == "" {
			label = a.Name
		}
		if member != nil && a.MemberID != nil && *a.MemberID == member.ID {
			fmt.Fprintf(&b, "\n- your %s. Say: paid from my %s", a.Name, strings.ToLower(label))
			continue
		}
		who := ""
		for _, m := range members {
			if a.MemberID != nil && m.ID == *a.MemberID {
				who = m.Name
				break
			}
		}
		if who != "" {
			fmt.Fprintf(&b, "\n- %s %s. Say: paid from %s %s", who, a.Name, strings.ToLower(who), strings.ToLower(label))
		}
	}
	if member != nil {
		b.WriteString("\n")
		b.WriteString(currentDefaultHint(*member))
	}
	if r.hasPendingExpense(ctx, ident.LineUserID) {
		if sum := r.pendingExpenseSummary(ctx, ident.LineUserID); sum != "" {
			b.WriteString("\nPending: ")
			b.WriteString(sum)
			b.WriteString(". Reply with one of the paid-from lines above.")
		}
	}
	return b.String(), nil
}

func (r *Router) queryBalance(ctx context.Context) (string, error) {
	accounts, err := r.Svc.ListAccounts(ctx)
	if err != nil {
		return "", err
	}
	checking, credit := service.FamilyAccounts(accounts)
	if checking == nil {
		return "No family checking account yet. Add SCB on the web app.", nil
	}
	snaps, err := r.Svc.ListBalanceSnapshots(ctx, checking.ID)
	if err != nil {
		return "", err
	}
	if len(snaps) == 0 {
		return "No SCB balance snapshot yet. Add one on the Reconciliation page.", nil
	}
	var ccID *uuid.UUID
	if credit != nil {
		id := credit.ID
		ccID = &id
	}
	rep, err := r.Svc.EffectiveBalance(ctx, checking.ID, ccID)
	if err != nil {
		return "", err
	}
	return formatBalance(rep), nil
}

func formatBalance(rep service.EffectiveBalanceReport) string {
	return fmt.Sprintf(
		"Family checking effective balance: THB %s (snapshot THB %s, pending CC THB %s, outstanding claims THB %s).",
		formatSatangTHB(rep.EffectiveBalanceSatang),
		formatSatangTHB(rep.SnapshotBalanceSatang),
		formatSatangTHB(rep.PendingCCSatang),
		formatSatangTHB(rep.OutstandingClaimsSatang),
	)
}

func (r *Router) querySavings(ctx context.Context) (string, error) {
	goals, err := r.Svc.ListSavingsGoals(ctx)
	if err != nil {
		return "", err
	}
	return formatSavings(goals), nil
}

func formatSavings(goals []models.SavingsGoal) string {
	if len(goals) == 0 {
		return "No savings goals yet. Add them on the Savings page."
	}
	var b strings.Builder
	b.WriteString("Savings goals:")
	for _, g := range goals {
		fmt.Fprintf(&b, "\n%s: THB %s / %s", g.Name, formatSatangTHB(g.CurrentSatang), formatSatangTHB(g.TargetSatang))
	}
	return b.String()
}
