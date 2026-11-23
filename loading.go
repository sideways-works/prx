package prx

import "time"

// clock is time, as the worker reads it; tests set their own.
type clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, f func()) func()
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func (realClock) AfterFunc(d time.Duration, f func()) func() {
	t := time.AfterFunc(d, f)

	return func() { t.Stop() }
}
