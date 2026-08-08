package service

import "testing"

func TestCalculateAdminFee(t *testing.T) {
	cases := []struct{
		amount int64
		expected int64
	}{
		{amount: 10000, expected: 2500},
		{amount: 4999999, expected: 2500},
		{amount: 5000000, expected: 5000},
		{amount: 10000000, expected: 5000},
	}

	for _, c := range cases {
		got := calculateAdminFee(c.amount)
		if got != c.expected {
			t.Fatalf("for amount %d expected %d got %d", c.amount, c.expected, got)
		}
	}
}
