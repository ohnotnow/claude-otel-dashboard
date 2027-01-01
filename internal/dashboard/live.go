package dashboard

import "sync"

// liveFeed passes new events to every open page.
type liveFeed struct {
	mu       sync.Mutex
	watchers map[chan Event]struct{}
}

// watch returns a channel of events stored from now on, and a function to stop watching.
func (f *liveFeed) watch() (<-chan Event, func()) {
	watcher := make(chan Event, 2048)

	f.mu.Lock()
	defer f.mu.Unlock()

	if f.watchers == nil {
		f.watchers = map[chan Event]struct{}{}
	}
	f.watchers[watcher] = struct{}{}

	return watcher, func() { f.drop(watcher) }
}

func (f *liveFeed) drop(watcher chan Event) {
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.watchers, watcher)
}

// publish never waits. A page too far behind has its channel closed, and reconnects to catch up.
func (f *liveFeed) publish(events []Event) {
	f.mu.Lock()
	defer f.mu.Unlock()

	for watcher := range f.watchers {
		for _, event := range events {
			select {
			case watcher <- event:
				continue
			default:
			}

			close(watcher)
			delete(f.watchers, watcher)
			break
		}
	}
}
