package bot

import (
	"testing"
	"time"

	"github.com/hunterwilliams/familyfinance/internal/ai"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseExpenseMessage(t *testing.T) {
	in, ok := parseExpenseMessage("i spent 500 on groceries")
	require.True(t, ok)
	assert.Equal(t, "add_expense", in.Kind)
	assert.Equal(t, 500.0, in.AmountTHB)
	assert.Equal(t, "groceries", in.Description)

	in, ok = parseExpenseMessage("spent 350 on 7-Eleven")
	require.True(t, ok)
	assert.Equal(t, 350.0, in.AmountTHB)
	assert.Equal(t, "7-Eleven", in.Description)

	in, ok = parseExpenseMessage("spend 878 on groceries")
	require.True(t, ok)
	assert.Equal(t, 878.0, in.AmountTHB)
	assert.Equal(t, "groceries", in.Description)

	in, ok = parseExpenseMessage("spend 878 on groceries paid from hunter scb")
	require.True(t, ok)
	assert.Equal(t, 878.0, in.AmountTHB)
	assert.Equal(t, "groceries", in.Description)
	assert.Equal(t, "hunter scb", in.PaidFrom)

	in, ok = parseExpenseMessage("add 200 on groceries from my scb")
	require.True(t, ok)
	assert.Equal(t, 200.0, in.AmountTHB)
	assert.Equal(t, "groceries", in.Description)
	assert.Equal(t, "my scb", in.PaidFrom)

	phrase, ok := parsePaidFromFollowup("paid from hunter scb")
	require.True(t, ok)
	assert.Equal(t, "hunter scb", phrase)

	_, ok = parseExpenseMessage("what's the spend this month")
	assert.False(t, ok)

	_, ok = parseExpenseMessage("how much did we spend on groceries")
	assert.False(t, ok)
}

func TestNormalizeIntentCoercesLoggedSpend(t *testing.T) {
	in := normalizeIntent(ai.Intent{Kind: "query_spend", AmountTHB: 500, Description: "groceries"}, "i spent 500 on groceries")
	assert.Equal(t, "add_expense", in.Kind)
	assert.Equal(t, 500.0, in.AmountTHB)
	assert.Equal(t, "groceries", in.Description)
}

func TestNormalizeIntentQuestionHours(t *testing.T) {
	in := normalizeIntent(ai.Intent{Kind: "nanny_hours", Caregiver: "Nok"}, "what's the current extra hours for Nanny Nok this month?")
	assert.Equal(t, "query_nanny_hours", in.Kind)
}

func TestExpenseDateMonthOnly(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	assert.Equal(t, "2026-12-04", expenseDate("", now))
	assert.Equal(t, "2026-12-01", expenseDate("2026-12-01", now))
	assert.Equal(t, "2026-12-04", expenseDate("2026-12", now))
	assert.Equal(t, "2026-11-01", expenseDate("2026-11", now))
	assert.Equal(t, "2026-12-04", expenseDate("2023-12-04", now))
}

func TestQueryMonthPrefersMonthField(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	assert.Equal(t, "2026-11", resolveQueryMonth(ai.Intent{Month: "2026-11", Date: "2026-12-04"}, now))
	assert.Equal(t, "2026-12", resolveQueryMonth(ai.Intent{Date: "2026-12-04"}, now))
	assert.Equal(t, "2026-12", resolveQueryMonth(ai.Intent{Month: "2023-12"}, now))
	assert.Equal(t, "2026-12", resolveQueryMonth(ai.Intent{}, now))
	assert.Equal(t, "2025-11", resolveQueryMonth(ai.Intent{Month: "2025-11"}, now))
}
