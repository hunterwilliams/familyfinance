package bot

import (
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
	_, ok := ParseDeterministic("what's the spend this month", ParseHints{})
	assert.False(t, ok)
}

func TestParseDeterministicAmendWhenPending(t *testing.T) {
	_, ok := ParseDeterministic("paid from hunter scb", ParseHints{})
	assert.False(t, ok)

	in, ok := ParseDeterministic("paid from hunter scb", ParseHints{PendingExpense: true})
	require.True(t, ok)
	assert.Equal(t, "amend_funding", in.Kind)
	assert.Equal(t, "hunter scb", in.PaidFrom)
}

func TestParseDeterministicNannyQuestionSkipped(t *testing.T) {
	refs := []nanny.Ref{{Name: "Nok", DefaultStart: "08:00", DefaultEnd: "17:00", DefaultDays: []int{1, 2, 3, 4, 5}}}
	_, ok := ParseDeterministic("what's the extra hours for Nok this month", ParseHints{NannyRefs: refs})
	assert.False(t, ok)
}
