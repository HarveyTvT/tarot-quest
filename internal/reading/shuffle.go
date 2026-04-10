package reading

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

type DrawnCard struct {
	PositionIndex int
	CardID        int64
	Reversed      bool
}

func ShuffleAndDraw(cardIDs []int64, count int) ([]DrawnCard, error) {
	if count > len(cardIDs) {
		return nil, fmt.Errorf("cannot draw %d cards from deck of %d", count, len(cardIDs))
	}
	shuffled := make([]int64, len(cardIDs))
	copy(shuffled, cardIDs)
	for i := 0; i < count; i++ {
		remaining := len(shuffled) - i
		j, err := rand.Int(rand.Reader, big.NewInt(int64(remaining)))
		if err != nil {
			return nil, fmt.Errorf("crypto/rand: %w", err)
		}
		idx := i + int(j.Int64())
		shuffled[i], shuffled[idx] = shuffled[idx], shuffled[i]
	}
	drawn := make([]DrawnCard, count)
	for i := 0; i < count; i++ {
		rev, err := rand.Int(rand.Reader, big.NewInt(2))
		if err != nil {
			return nil, fmt.Errorf("crypto/rand: %w", err)
		}
		drawn[i] = DrawnCard{
			PositionIndex: i,
			CardID:        shuffled[i],
			Reversed:      rev.Int64() == 1,
		}
	}
	return drawn, nil
}
