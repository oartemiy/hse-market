package domain

import "errors"

var ErrInvalidAmount = errors.New("amount must be a positive integer in kopecks")

// Amount represents a positive amount in kopecks.
type Amount struct {
	kopecks int64
}

func NewAmount(kopecks int64) (Amount, error) {
	if kopecks <= 0 {
		return Amount{}, ErrInvalidAmount
	}
	return Amount{kopecks: kopecks}, nil
}

func (a Amount) Kopecks() int64 {
	return a.kopecks
}
