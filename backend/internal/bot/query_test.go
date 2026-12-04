package bot

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hunterwilliams/familyfinance/internal/models"
	"github.com/hunterwilliams/familyfinance/internal/service"
	"github.com/stretchr/testify/assert"
)

func TestMonthFromIntent(t *testing.T) {
	assert.Equal(t, "2026-03", monthFromIntent("2026-03-15"))
	assert.Equal(t, "2026-12", monthFromIntent("2026-12"))
	assert.NotEmpty(t, monthFromIntent(""))
	assert.NotEmpty(t, monthFromIntent("not-a-date"))
}

func TestNannyTotals(t *testing.T) {
	id := uuid.New()
	other := uuid.New()
	cg := models.Caregiver{ID: id, Name: "Nok", HourlyRateSatang: 10000}
	entries := []models.CaregiverHourEntry{
		{CaregiverID: id, Hours: 2},
		{CaregiverID: id, Hours: 1.5},
		{CaregiverID: id, Hours: -8},
		{CaregiverID: other, Hours: 10},
	}
	tot := nannyTotals(cg, entries)
	assert.Equal(t, 3.5, tot.Extra)
	assert.Equal(t, -8.0, tot.Holiday)
	assert.Equal(t, -4.5, tot.Net)
	assert.Equal(t, int64(-45000), tot.CostSatang)
}

func TestCaregiversForHoursQuery(t *testing.T) {
	nok := models.Caregiver{Name: "Nok"}
	mai := models.Caregiver{Name: "Mai"}
	cgs := []models.Caregiver{nok, mai}

	all := caregiversForHoursQuery("", cgs)
	assert.Len(t, all, 2)

	named := caregiversForHoursQuery("nok", cgs)
	assert.Len(t, named, 1)
	assert.Equal(t, "Nok", named[0].Name)

	assert.Nil(t, caregiversForHoursQuery("Nobody", cgs))
}

func TestJointInMonthExcludesSplitsAndOtherMonths(t *testing.T) {
	in := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	out := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	txns := []models.Transaction{
		{IsJoint: true, AmountSatang: 35000, TransactionDate: in, Description: "7-Eleven"},
		{IsJoint: false, AmountSatang: 99900, TransactionDate: in, Description: "split lunch"},
		{IsJoint: true, AmountSatang: 10000, TransactionDate: out, Description: "old"},
	}
	got := jointInMonth(txns, "2026-12")
	assert.Len(t, got, 1)
	assert.Equal(t, int64(35000), got[0].AmountSatang)
	assert.Equal(t, "Family spend 2026-12: THB 350.00 (1 expenses).", formatSpend("2026-12", got))
}

func TestFormatRecent(t *testing.T) {
	d1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	txns := []models.Transaction{
		{IsJoint: true, AmountSatang: 10000, TransactionDate: d1, Description: "first"},
		{IsJoint: true, AmountSatang: 20000, TransactionDate: d2, Description: "later"},
	}
	msg := formatRecent("2026-12", txns, 6)
	assert.Contains(t, msg, "later")
	assert.True(t, strings.Index(msg, "later") < strings.Index(msg, "first"))
	assert.Equal(t, "No family expenses in 2026-12.", formatRecent("2026-12", nil, 6))
}

func TestFormatContribMeAndAll(t *testing.T) {
	meID, themID := uuid.New(), uuid.New()
	me := models.Member{ID: meID, Name: "Hunter"}
	them := models.Member{ID: themID, Name: "Partner"}
	report := service.ContributionReport{
		OverallOutstanding: 250000,
		Members: []service.ContributionMember{
			{MemberID: meID.String(), OutstandingSatang: 100000, CashSatang: 400000, DebtSatang: 0, OverallOutstanding: 150000},
			{MemberID: themID.String(), OutstandingSatang: 150000, CashSatang: 0, DebtSatang: 50000, OverallOutstanding: 250000},
		},
	}
	meMsg := formatContribMe(&me, "2026-12", report)
	assert.Contains(t, meMsg, "Hunter 2026-12")
	assert.Contains(t, meMsg, "remaining THB 1000.00")
	assert.Contains(t, meMsg, "cash THB 4000.00")
	assert.NotContains(t, meMsg, "Partner")

	allMsg := formatContribAll([]models.Member{me, them}, "2026-12", report)
	assert.Contains(t, allMsg, "Hunter: remaining THB 1000.00")
	assert.Contains(t, allMsg, "Partner: remaining THB 1500.00")
	assert.Contains(t, allMsg, "Household outstanding THB 2500.00")
}

func TestFormatSavingsAndHelp(t *testing.T) {
	assert.Contains(t, formatSavings(nil), "No savings goals")
	msg := formatSavings([]models.SavingsGoal{{Name: "Emergency", CurrentSatang: 100000, TargetSatang: 500000}})
	assert.Contains(t, msg, "Emergency: THB 1000.00 / 5000.00")
	help := helpMessage()
	assert.Contains(t, help, "extra hours")
	assert.Contains(t, help, "what's the spend this month")
	assert.Contains(t, help, "savings goals")
}

func TestFormatLastNannyHours(t *testing.T) {
	id := uuid.New()
	cg := models.Caregiver{ID: id, Name: "Pooja"}
	start, end := "07:00", "17:00"
	entries := []models.CaregiverHourEntry{{
		CaregiverID: id,
		WorkDate:    time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC),
		StartTime:   &start,
		EndTime:     &end,
		Hours:       1.5,
		Kind:        "extra",
		Note:        "came early",
	}}
	msg := formatLastNannyHours([]models.Caregiver{cg}, entries)
	assert.Contains(t, msg, "Pooja")
	assert.Contains(t, msg, "2026-12-04")
	assert.Contains(t, msg, "07:00–17:00")
	assert.Contains(t, msg, "1.50h")
	assert.Contains(t, msg, "came early")
}

func TestFormatNannyHours(t *testing.T) {
	id := uuid.New()
	cg := models.Caregiver{ID: id, Name: "Nok", HourlyRateSatang: 15000}
	entries := []models.CaregiverHourEntry{{CaregiverID: id, Hours: 2}}
	msg := formatNannyHours("2026-12", []models.Caregiver{cg}, entries)
	assert.Contains(t, msg, "Nok: extra 2.00h")
	assert.Contains(t, msg, "net 2.00h")
	assert.Contains(t, msg, "THB 300.00")
}
