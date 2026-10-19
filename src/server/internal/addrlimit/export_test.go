package addrlimit

// SetMaxTracked sets how many addresses l counts at once, so a test can fill
// it.
func SetMaxTracked(l *Limiter, n int) { l.max = n }

// Tracked returns how many addresses l counts now.
func Tracked(l *Limiter) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.seen)
}
