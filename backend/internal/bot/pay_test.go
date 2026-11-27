package bot

import (
	"testing"

	"github.com/hunterwilliams/familyfinance/internal/domain/funding"
	"github.com/stretchr/testify/assert"
)

func TestParsePayCommand(t *testing.T) {
	from, ok := parsePayCommand("/pay family")
	assert.True(t, ok)
	assert.Equal(t, funding.FamilyChecking, from)

	from, ok = parsePayCommand("/default personal")
	assert.True(t, ok)
	assert.Equal(t, funding.Personal, from)

	_, ok = parsePayCommand("spent 350")
	assert.False(t, ok)
}
