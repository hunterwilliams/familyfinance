package bot

import (
	"testing"

	"github.com/hunterwilliams/familyfinance/internal/models"
	"github.com/stretchr/testify/assert"
)

func TestParseContributeCommand(t *testing.T) {
	a, ok := parseContributeCommand("/due")
	assert.True(t, ok)
	assert.True(t, a.Status)

	a, ok = parseContributeCommand("/contrib")
	assert.True(t, ok)
	assert.True(t, a.Status)

	a, ok = parseContributeCommand("/contrib 5000")
	assert.True(t, ok)
	assert.False(t, a.Status)
	assert.Equal(t, models.ContributionKindCash, a.Kind)
	assert.Equal(t, 5000.0, a.AmountTHB)
	assert.Equal(t, "", a.Month)

	a, ok = parseContributeCommand("/contribute debt 3,000 2026-12")
	assert.True(t, ok)
	assert.Equal(t, models.ContributionKindDebt, a.Kind)
	assert.Equal(t, 3000.0, a.AmountTHB)
	assert.Equal(t, "2026-12", a.Month)

	_, ok = parseContributeCommand("/pay family")
	assert.False(t, ok)
}
