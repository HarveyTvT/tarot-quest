package reading_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/harveytvt/tarot-quest/internal/reading"
)

func TestShuffleAndDraw(t *testing.T) {
	cardIDs := make([]int64, 78)
	for i := range cardIDs {
		cardIDs[i] = int64(i + 1)
	}
	drawn, err := reading.ShuffleAndDraw(cardIDs, 3)
	require.NoError(t, err)
	require.Len(t, drawn, 3)
	seen := make(map[int64]bool)
	for i, d := range drawn {
		require.Equal(t, i, d.PositionIndex)
		require.True(t, d.CardID >= 1 && d.CardID <= 78)
		require.False(t, seen[d.CardID])
		seen[d.CardID] = true
	}
}

func TestShuffleAndDraw_TooFew(t *testing.T) {
	_, err := reading.ShuffleAndDraw([]int64{1, 2}, 5)
	require.Error(t, err)
}
