package usage

import "testing"

func TestNewPercentBoundaries(t *testing.T) {
	t.Parallel()

	cases := []float64{0, 100, 42.5}
	for _, value := range cases {
		value := value
		t.Run("value", func(t *testing.T) {
			t.Parallel()
			percent, err := NewPercent(value)
			if err != nil {
				t.Fatalf("expected no error for %v, got %v", value, err)
			}
			if percent.Float64() != value {
				t.Fatalf("expected %v, got %v", value, percent.Float64())
			}
		})
	}
}

func TestNewPercentInvalid(t *testing.T) {
	t.Parallel()

	_, errLow := NewPercent(-1)
	if errLow == nil {
		t.Fatal("expected error for -1")
	}

	_, errHigh := NewPercent(101)
	if errHigh == nil {
		t.Fatal("expected error for 101")
	}
}
