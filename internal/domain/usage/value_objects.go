package usage

import "time"

type Percent float64

func NewPercent(value float64) (Percent, error) {
	if value < 0 || value > 100 {
		return 0, DomainError{Kind: ErrorKindParse, Message: "percent out of range"}
	}
	return Percent(value), nil
}

func (p Percent) Float64() float64 {
	return float64(p)
}

func Float64Ptr(value float64) *float64 {
	v := value
	return &v
}

func Int64Ptr(value int64) *int64 {
	v := value
	return &v
}

func StringPtr(value string) *string {
	v := value
	return &v
}

func TimePtr(value time.Time) *time.Time {
	v := value
	return &v
}
