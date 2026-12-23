package site

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"misk-club-bot/internal/texts"
)

func TestActiveSeasonBoundaries(t *testing.T) {
	loc := texts.Location()
	for _, tc := range []struct {
		name string
		now  time.Time
		want bool
	}{
		{"last second before", time.Date(2026, 12, 19, 23, 59, 59, 0, loc), false},
		{"first second", time.Date(2026, 12, 20, 0, 0, 0, 0, loc), true},
		{"new year", time.Date(2027, 1, 1, 0, 0, 0, 0, loc), true},
		{"last second", time.Date(2027, 1, 10, 23, 59, 59, 0, loc), true},
		{"first second after", time.Date(2027, 1, 11, 0, 0, 0, 0, loc), false},
		{"club timezone, not UTC", time.Date(2026, 12, 19, 23, 30, 0, 0, time.UTC), true},
		{"summer", time.Date(2027, 7, 1, 12, 0, 0, 0, loc), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := activeSeason(seasons, tc.now)
			assert.Equal(t, tc.want, ok)
			if tc.want {
				assert.Equal(t, "infant-jesus", got.persona)
			}
		})
	}
}

func TestActiveSeasonWithinYearAndOrder(t *testing.T) {
	list := []season{
		{persona: "first", from: monthDay{time.March, 1}, to: monthDay{time.March, 8}},
		{persona: "second", from: monthDay{time.March, 8}, to: monthDay{time.April, 1}},
	}
	at := func(month time.Month, day int) string {
		got, _ := activeSeason(list, time.Date(2027, month, day, 12, 0, 0, 0, texts.Location()))
		return got.persona
	}
	assert.Equal(t, "", at(time.February, 28))
	assert.Equal(t, "first", at(time.March, 1))
	assert.Equal(t, "first", at(time.March, 8))
	assert.Equal(t, "second", at(time.March, 9))
	assert.Equal(t, "", at(time.April, 2))
}
