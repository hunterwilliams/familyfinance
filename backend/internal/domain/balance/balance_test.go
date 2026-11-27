package balance_test

import (
	"testing"

	"github.com/hunterwilliams/familyfinance/internal/domain/balance"
	"github.com/hunterwilliams/familyfinance/internal/domain/money"
	"github.com/stretchr/testify/assert"
)

func TestEffectiveCheckingBalance(t *testing.T) {
	result := balance.EffectiveCheckingBalance(balance.Input{
		LatestSnapshot:       money.THB(10000),
		PendingCCCharges:     0,
		OutstandingClaims:    money.THB(2000),
		PayoutsSinceSnapshot: 0,
	})
	assert.Equal(t, money.THB(8000), result)
}

func TestEffectiveCheckingBalance_PayoutAfterSnapshot(t *testing.T) {
	result := balance.EffectiveCheckingBalance(balance.Input{
		LatestSnapshot:       money.THB(10000),
		PendingCCCharges:     0,
		OutstandingClaims:    0,
		PayoutsSinceSnapshot: money.THB(2000),
	})
	assert.Equal(t, money.THB(8000), result)
}

func TestReconcile(t *testing.T) {
	r := balance.Reconcile(money.THB(10000), money.THB(9800))
	assert.Equal(t, money.THB(200), r.Gap)
}
