package clock

import "time"

type Real struct{}

func (Real) Now() time.Time {
	return time.Now()
}

type Fixed struct {
	Current time.Time
}

func (f Fixed) Now() time.Time {
	return f.Current
}
