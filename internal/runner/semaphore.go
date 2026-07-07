package runner

// semaphore bounds the number of devices tested concurrently. A nil channel
// (limit <= 0) means unbounded: acquire/release are no-ops.
type semaphore struct {
	ch chan struct{}
}

func newSemaphore(limit int) semaphore {
	if limit <= 0 {
		return semaphore{}
	}
	return semaphore{ch: make(chan struct{}, limit)}
}

func (s semaphore) acquire() {
	if s.ch != nil {
		s.ch <- struct{}{}
	}
}

func (s semaphore) release() {
	if s.ch != nil {
		<-s.ch
	}
}
