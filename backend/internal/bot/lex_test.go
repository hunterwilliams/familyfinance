package bot

import (
	"strings"
	"testing"

	"github.com/hunterwilliams/familyfinance/internal/domain/nanny"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLexSpendGroceries(t *testing.T) {
	lx := LexMessage("spend 878 on groceries")
	assert.True(t, lx.HasAmount)
	assert.Equal(t, 878.0, lx.Amount)
	assert.Equal(t, "groceries", lx.Item)
	assert.True(t, lx.SpendVerb)
	assert.False(t, lx.Question)
}

func TestLexPaidFromFollowup(t *testing.T) {
	lx := LexMessage("paid from hunter scb")
	assert.True(t, lx.PaidFromFollowup)
	assert.Equal(t, "hunter scb", lx.PaidFrom)
	assert.False(t, lx.HasAmount)
}

func TestLexQuestionSpend(t *testing.T) {
	lx := LexMessage("what's the spend this month")
	assert.True(t, lx.Question)
	assert.True(t, lx.SpendVerb)
}

func TestParseDeterministicExpenseNoAI(t *testing.T) {
	in, ok := ParseDeterministic("spend 878 on groceries", ParseHints{})
	require.True(t, ok)
	assert.Equal(t, "add_expense", in.Kind)
	assert.Equal(t, 878.0, in.AmountTHB)
	assert.Equal(t, "groceries", in.Description)
}

func TestParseDeterministicQuestionIsNotExpense(t *testing.T) {
	in, ok := ParseDeterministic("what's the spend this month", ParseHints{})
	require.True(t, ok)
	assert.Equal(t, "query_spend", in.Kind)
}

func TestParseExpensesThisMonthQuestion(t *testing.T) {
	in, ok := ParseDeterministic("expenses this month?", ParseHints{})
	require.True(t, ok)
	assert.Equal(t, "query_spend", in.Kind)
}

func TestParseDeterministicAmendWhenPending(t *testing.T) {
	_, ok := ParseDeterministic("paid from hunter scb", ParseHints{})
	assert.False(t, ok)

	in, ok := ParseDeterministic("paid from hunter scb", ParseHints{PendingExpense: true})
	require.True(t, ok)
	assert.Equal(t, "amend_funding", in.Kind)
	assert.Equal(t, "hunter scb", in.PaidFrom)

	in, ok = ParseDeterministic("paid from scb", ParseHints{PendingExpense: true})
	require.True(t, ok)
	assert.Equal(t, "amend_funding", in.Kind)
	assert.Equal(t, "scb", in.PaidFrom)

	in, ok = ParseDeterministic("200 paid from my scb", ParseHints{PendingExpense: true})
	require.True(t, ok)
	assert.Equal(t, "amend_funding", in.Kind)
	assert.Equal(t, "my scb", in.PaidFrom)
}

func TestParsePaidFromMeNotFamily(t *testing.T) {
	in, ok := ParseDeterministic("Paid from me not family checking", ParseHints{PendingExpense: true})
	require.True(t, ok)
	assert.Equal(t, "amend_funding", in.Kind)
	assert.True(t, strings.Contains(strings.ToLower(in.PaidFrom), "me"))
}

func TestParseGroceriesViaMe(t *testing.T) {
	in, ok := ParseDeterministic("878 on groceries via me", ParseHints{})
	require.True(t, ok)
	assert.Equal(t, "add_expense", in.Kind)
	assert.Equal(t, 878.0, in.AmountTHB)
	assert.Equal(t, "groceries", in.Description)
	assert.Equal(t, "me", in.PaidFrom)
}

func TestParsePaymentOptionsQuery(t *testing.T) {
	in, ok := ParseDeterministic("What payment options do I have", ParseHints{})
	require.True(t, ok)
	assert.Equal(t, "query_pay_options", in.Kind)
}

func TestParseGroceriesFromMySCB(t *testing.T) {
	in, ok := ParseDeterministic("200 for groceries from my scb", ParseHints{})
	require.True(t, ok)
	assert.Equal(t, "add_expense", in.Kind)
	assert.Equal(t, 200.0, in.AmountTHB)
	assert.Equal(t, "groceries", in.Description)
	assert.Equal(t, "my scb", in.PaidFrom)
}

func TestParseAddOnGroceries(t *testing.T) {
	in, ok := ParseDeterministic("add 200 on groceries", ParseHints{})
	require.True(t, ok)
	assert.Equal(t, "add_expense", in.Kind)
	assert.Equal(t, 200.0, in.AmountTHB)
	assert.Equal(t, "groceries", in.Description)
}

func TestParseLastRecordedNannyHours(t *testing.T) {
	refs := []nanny.Ref{{Name: "Pooja", DefaultStart: "08:00", DefaultEnd: "17:00", DefaultDays: []int{1, 2, 3, 4, 5}}}
	in, ok := ParseDeterministic("last recorded work hours for nanny?", ParseHints{NannyRefs: refs})
	require.True(t, ok)
	assert.Equal(t, "query_nanny_hours", in.Kind)
	assert.Equal(t, "last", in.Scope)

	in, ok = ParseDeterministic("last recorded work hours for pooja", ParseHints{NannyRefs: refs})
	require.True(t, ok)
	assert.Equal(t, "query_nanny_hours", in.Kind)
	assert.Equal(t, "last", in.Scope)
	assert.Equal(t, "Pooja", in.Caregiver)
}

func TestParsePoojaHoursQuery(t *testing.T) {
	refs := []nanny.Ref{{Name: "Pooja", DefaultStart: "08:00", DefaultEnd: "17:00", DefaultDays: []int{1, 2, 3, 4, 5}}}
	in, ok := ParseDeterministic("how many hours has pooja worked this month", ParseHints{NannyRefs: refs})
	require.True(t, ok)
	assert.Equal(t, "query_nanny_hours", in.Kind)
	assert.Equal(t, "Pooja", in.Caregiver)
}

func TestParseDeterministicNannyQuestionUsesQuery(t *testing.T) {
	refs := []nanny.Ref{{Name: "Nok", DefaultStart: "08:00", DefaultEnd: "17:00", DefaultDays: []int{1, 2, 3, 4, 5}}}
	in, ok := ParseDeterministic("what's the extra hours for Nok this month", ParseHints{NannyRefs: refs})
	require.True(t, ok)
	assert.Equal(t, "query_nanny_hours", in.Kind)
	assert.Equal(t, "Nok", in.Caregiver)
}
