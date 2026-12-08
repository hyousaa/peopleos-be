package clock

import "time"

type Clock interface {
	Now() time.Time
}

type Real struct{}

func (Real) Now() time.Time {
	return time.Now().UTC()
}

type Fake struct {
	NowValue time.Time
}

func (f *Fake) Now() time.Time {
	return f.NowValue
}

func (f *Fake) Advance(d time.Duration) {
	f.NowValue = f.NowValue.Add(d)
}
