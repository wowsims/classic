package core

import (
	"math"
	"testing"
)

func TestGetRageConversion(t *testing.T) {
	cases := []struct {
		level    int32
		expected float64
	}{
		{20, 62.69},
		{25, 82.25},
		{40, 140.5},
		{44, 159.554},
		{60, 230.6},
		{63, 243.639},
	}

	for _, c := range cases {
		actual := GetRageConversion(c.level)
		if math.Abs(actual-c.expected) > 0.01 {
			t.Errorf("GetRageConversion(%d) = %.4f, expected %.3f", c.level, actual, c.expected)
		}
	}
}
