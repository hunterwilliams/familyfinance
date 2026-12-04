package repository

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseMonthGregorian(t *testing.T) {
	got, err := ParseMonth("2026-11")
	require.NoError(t, err)
	assert.Equal(t, 2026, got.Year())
	assert.Equal(t, time.November, got.Month())
}

func TestParseMonthYYYYMMDD(t *testing.T) {
	got, err := ParseMonth("2026-11-15")
	require.NoError(t, err)
	assert.Equal(t, 2026, got.Year())
	assert.Equal(t, time.November, got.Month())
}

func TestParseMonthBuddhistYear(t *testing.T) {
	got, err := ParseMonth("2569-12")
	require.NoError(t, err)
	assert.Equal(t, 2026, got.Year())
	assert.Equal(t, time.December, got.Month())
}

func TestParseMonthRejectsEmptyAndRange(t *testing.T) {
	_, err := ParseMonth("")
	assert.Error(t, err)
	_, err = ParseMonth("1999-01")
	assert.Error(t, err)
	_, err = ParseMonth("2101-01")
	assert.Error(t, err)
}
