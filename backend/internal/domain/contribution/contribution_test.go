package contribution_test

import (
	"testing"
	"time"

	"github.com/hunterwilliams/familyfinance/internal/domain/contribution"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func jan(year int) time.Time {
	return time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
}

func feb(year int) time.Time {
	return time.Date(year, 2, 1, 0, 0, 0, 0, time.UTC)
}

func dec(year int) time.Time {
	return time.Date(year, 12, 1, 0, 0, 0, 0, time.UTC)
}

func TestEqualDefaultNoLines(t *testing.T) {
	rows := contribution.Build(contribution.Input{
		Members: []contribution.MemberConfig{
			{ID: "a"},
			{ID: "b"},
		},
		DefaultSatang: 10_000_00,
		StartMonth:    jan(2026),
		ViewMonth:     jan(2026),
		NowMonth:      jan(2026),
	})
	require.Len(t, rows, 2)
	for _, r := range rows {
		assert.True(t, r.UsesDefault)
		assert.Equal(t, int64(10_000_00), r.DesiredSatang)
		assert.Equal(t, int64(10_000_00), r.OutstandingSatang)
		assert.Equal(t, int64(0), r.OverpaidSatang)
		assert.Equal(t, int64(10_000_00), r.OverallOutstanding)
	}
}

func TestOneOverride(t *testing.T) {
	override := int64(15_000_00)
	rows := contribution.Build(contribution.Input{
		Members: []contribution.MemberConfig{
			{ID: "a"},
			{ID: "b", Override: &override},
		},
		DefaultSatang: 10_000_00,
		StartMonth:    jan(2026),
		ViewMonth:     jan(2026),
		NowMonth:      jan(2026),
	})
	assert.True(t, rows[0].UsesDefault)
	assert.Equal(t, int64(10_000_00), rows[0].DesiredSatang)
	assert.False(t, rows[1].UsesDefault)
	assert.Equal(t, int64(15_000_00), rows[1].DesiredSatang)
	assert.Equal(t, int64(15_000_00), rows[1].OutstandingSatang)
}

func TestCashAndDebtFillDesired(t *testing.T) {
	rows := contribution.Build(contribution.Input{
		Members:       []contribution.MemberConfig{{ID: "a"}},
		DefaultSatang: 10_000_00,
		StartMonth:    jan(2026),
		ViewMonth:     jan(2026),
		NowMonth:      jan(2026),
		Lines: []contribution.Line{
			{MemberID: "a", Kind: contribution.KindCash, AmountSatang: 6_000_00, Month: jan(2026)},
			{MemberID: "a", Kind: contribution.KindDebt, AmountSatang: 4_000_00, Month: jan(2026)},
		},
	})
	require.Len(t, rows, 1)
	assert.Equal(t, int64(6_000_00), rows[0].CashSatang)
	assert.Equal(t, int64(4_000_00), rows[0].DebtSatang)
	assert.Equal(t, int64(0), rows[0].OutstandingSatang)
	assert.Equal(t, int64(0), rows[0].OverpaidSatang)
}

func TestOverpayDoesNotGoNegative(t *testing.T) {
	rows := contribution.Build(contribution.Input{
		Members:       []contribution.MemberConfig{{ID: "a"}},
		DefaultSatang: 10_000_00,
		StartMonth:    jan(2026),
		ViewMonth:     jan(2026),
		NowMonth:      jan(2026),
		Lines: []contribution.Line{
			{MemberID: "a", Kind: contribution.KindCash, AmountSatang: 12_000_00, Month: jan(2026)},
		},
	})
	assert.Equal(t, int64(0), rows[0].OutstandingSatang)
	assert.Equal(t, int64(2_000_00), rows[0].OverpaidSatang)
}

func TestCumulativeAcrossTwoMonths(t *testing.T) {
	rows := contribution.Build(contribution.Input{
		Members:       []contribution.MemberConfig{{ID: "a"}},
		DefaultSatang: 10_000_00,
		StartMonth:    jan(2026),
		ViewMonth:     feb(2026),
		NowMonth:      feb(2026),
		Lines: []contribution.Line{
			{MemberID: "a", Kind: contribution.KindCash, AmountSatang: 10_000_00, Month: jan(2026)},
		},
	})
	assert.Equal(t, int64(10_000_00), rows[0].OutstandingSatang)
	assert.Equal(t, int64(0), rows[0].CashSatang)
	assert.Equal(t, int64(10_000_00), rows[0].OverallCash)
	assert.Equal(t, int64(20_000_00), rows[0].OverallDesired)
	assert.Equal(t, int64(10_000_00), rows[0].OverallOutstanding)
}

func TestOverpayRollsToNextMonth(t *testing.T) {
	rows := contribution.Build(contribution.Input{
		Members:       []contribution.MemberConfig{{ID: "a"}},
		DefaultSatang: 10_000_00,
		StartMonth:    jan(2026),
		ViewMonth:     feb(2026),
		NowMonth:      feb(2026),
		Lines: []contribution.Line{
			{MemberID: "a", Kind: contribution.KindCash, AmountSatang: 12_000_00, Month: jan(2026)},
		},
	})
	assert.Equal(t, int64(2_000_00), rows[0].AppliedCreditSatang)
	assert.Equal(t, int64(8_000_00), rows[0].OutstandingSatang)
	assert.Equal(t, int64(8_000_00), rows[0].OverallOutstanding)
	hist := contribution.History(contribution.Input{
		Members:       []contribution.MemberConfig{{ID: "a"}},
		DefaultSatang: 10_000_00,
		StartMonth:    jan(2026),
		ViewMonth:     feb(2026),
		NowMonth:      feb(2026),
		Lines: []contribution.Line{
			{MemberID: "a", Kind: contribution.KindCash, AmountSatang: 12_000_00, Month: jan(2026)},
		},
	})
	require.Len(t, hist, 2)
	assert.Equal(t, int64(0), hist[0].OutstandingSatang)
	assert.Equal(t, int64(8_000_00), hist[1].OutstandingSatang)
}

func TestStartMonthExcludesEarlier(t *testing.T) {
	rows := contribution.Build(contribution.Input{
		Members:       []contribution.MemberConfig{{ID: "a"}},
		DefaultSatang: 10_000_00,
		StartMonth:    jan(2026),
		ViewMonth:     jan(2026),
		NowMonth:      jan(2026),
		Lines: []contribution.Line{
			{MemberID: "a", Kind: contribution.KindCash, AmountSatang: 10_000_00, Month: dec(2025)},
		},
	})
	assert.Equal(t, int64(0), rows[0].OverallCash)
	assert.Equal(t, int64(10_000_00), rows[0].OverallOutstanding)
	assert.Equal(t, int64(0), rows[0].CashSatang)
}

func TestMonthTargetLocksThatMonthOnly(t *testing.T) {
	janAmt := int64(10_000_00)
	febAmt := int64(15_000_00)
	targets := []contribution.MonthTarget{
		{MemberID: "a", Month: jan(2026), AmountSatang: janAmt},
		{MemberID: "a", Month: feb(2026), AmountSatang: febAmt},
	}
	janRows := contribution.Build(contribution.Input{
		Members:       []contribution.MemberConfig{{ID: "a"}},
		DefaultSatang: 99_000_00,
		StartMonth:    jan(2026),
		ViewMonth:     jan(2026),
		NowMonth:      feb(2026),
		Targets:       targets,
	})
	febRows := contribution.Build(contribution.Input{
		Members:       []contribution.MemberConfig{{ID: "a"}},
		DefaultSatang: 99_000_00,
		StartMonth:    jan(2026),
		ViewMonth:     feb(2026),
		NowMonth:      feb(2026),
		Targets:       targets,
	})
	assert.True(t, janRows[0].UsesMonthTarget)
	assert.Equal(t, janAmt, janRows[0].DesiredSatang)
	assert.Equal(t, febAmt, febRows[0].DesiredSatang)
	assert.Equal(t, janAmt+febAmt, febRows[0].OverallDesired)
	assert.Equal(t, janAmt+febAmt, febRows[0].OverallOutstanding)
}

func TestHouseholdDefaultDoesNotRewriteStoredMonth(t *testing.T) {
	targets := []contribution.MonthTarget{
		{MemberID: "a", Month: jan(2026), AmountSatang: 10_000_00},
	}
	rows := contribution.Build(contribution.Input{
		Members:       []contribution.MemberConfig{{ID: "a"}},
		DefaultSatang: 15_000_00,
		StartMonth:    jan(2026),
		ViewMonth:     jan(2026),
		NowMonth:      jan(2026),
		Targets:       targets,
	})
	assert.Equal(t, int64(10_000_00), rows[0].DesiredSatang)
	assert.Equal(t, int64(15_000_00), rows[0].FallbackSatang)
	assert.True(t, rows[0].UsesMonthTarget)
}

func TestHistorySumsEachMonth(t *testing.T) {
	hist := contribution.History(contribution.Input{
		Members:       []contribution.MemberConfig{{ID: "a"}, {ID: "b"}},
		DefaultSatang: 10_000_00,
		StartMonth:    jan(2026),
		ViewMonth:     feb(2026),
		NowMonth:      feb(2026),
		Targets: []contribution.MonthTarget{
			{MemberID: "a", Month: feb(2026), AmountSatang: 12_000_00},
			{MemberID: "b", Month: feb(2026), AmountSatang: 12_000_00},
		},
		Lines: []contribution.Line{
			{MemberID: "a", Kind: contribution.KindCash, AmountSatang: 10_000_00, Month: jan(2026)},
		},
	})
	require.Len(t, hist, 2)
	assert.Equal(t, int64(20_000_00), hist[0].DesiredSatang)
	assert.Equal(t, int64(10_000_00), hist[0].CashSatang)
	assert.Equal(t, int64(10_000_00), hist[0].OutstandingSatang)
	assert.Equal(t, int64(24_000_00), hist[1].DesiredSatang)
	assert.Equal(t, int64(24_000_00), hist[1].OutstandingSatang)
}

func TestViewMonthBeforeStartStillShowsThatMonth(t *testing.T) {
	in := contribution.Input{
		Members:       []contribution.MemberConfig{{ID: "a"}},
		DefaultSatang: 10_000_00,
		StartMonth:    feb(2026),
		ViewMonth:     jan(2026),
		NowMonth:      feb(2026),
	}
	rows := contribution.Build(in)
	require.Len(t, rows, 1)
	assert.Equal(t, int64(10_000_00), rows[0].DesiredSatang)
	assert.Equal(t, int64(10_000_00), rows[0].OverallDesired)

	hist := contribution.History(in)
	require.Len(t, hist, 2)
	assert.True(t, hist[0].Month.Equal(jan(2026)))
	assert.Equal(t, int64(10_000_00), hist[0].DesiredSatang)
	assert.True(t, hist[1].Month.Equal(feb(2026)))
}

func TestFirstOfMonthKeepsLocalCalendarDate(t *testing.T) {
	loc := time.FixedZone("ICT", 7*3600)
	got := contribution.FirstOfMonth(time.Date(2026, 11, 1, 0, 0, 0, 0, loc))
	assert.Equal(t, 2026, got.Year())
	assert.Equal(t, time.November, got.Month())
	assert.Equal(t, time.UTC, got.Location())
}

func TestZeroStartUsesNowMonth(t *testing.T) {
	rows := contribution.Build(contribution.Input{
		Members:       []contribution.MemberConfig{{ID: "a"}},
		DefaultSatang: 5_000_00,
		ViewMonth:     feb(2026),
		NowMonth:      feb(2026),
		Lines: []contribution.Line{
			{MemberID: "a", Kind: contribution.KindCash, AmountSatang: 5_000_00, Month: jan(2026)},
		},
	})
	assert.Equal(t, int64(0), rows[0].OverallCash)
	assert.Equal(t, int64(5_000_00), rows[0].OverallOutstanding)
}
