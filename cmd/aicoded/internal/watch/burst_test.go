package watch

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/assert"
)

// The watched folder lies below a device, so no path below it exists.
const (
	quiet = 100 * time.Millisecond
	root  = "/dev/null/app"
	a, b  = root + "/a.go", root + "/b.go"
)

// fake runs a watcher of root in the current bubble that gets its events from the returned channel,
// which the test closes to stop it.
func fake() (*Watcher, chan<- fsnotify.Event) {
	events := make(chan fsnotify.Event)
	w := newWatcher(&fsnotify.Watcher{Events: events, Errors: make(chan error)}, root, func(string) bool { return false }, quiet)
	go w.run()
	return w, events
}

// pending returns the burst the watcher waits to send, if any, once the bubble is idle.
func pending(w *Watcher) []string {
	synctest.Wait()
	select {
	case paths := <-w.Changes():
		return paths
	default:
		return nil
	}
}

func TestBurstsAreCoalesced(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, events := fake()
		defer close(events)
		for range 5 {
			events <- fsnotify.Event{Name: a, Op: fsnotify.Write}
			time.Sleep(quiet - time.Millisecond)
		}
		events <- fsnotify.Event{Name: b, Op: fsnotify.Create}
		assert.Nil(t, pending(w), "nothing is sent before the quiet period")
		time.Sleep(quiet)
		assert.Equal(t, []string{a, b}, pending(w))
		time.Sleep(3 * quiet)
		assert.Nil(t, pending(w))
	})
}

func TestAQuietPeriodEndsABurst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, events := fake()
		defer close(events)
		events <- fsnotify.Event{Name: a, Op: fsnotify.Write}
		time.Sleep(quiet)
		assert.Equal(t, []string{a}, pending(w))
		events <- fsnotify.Event{Name: b, Op: fsnotify.Write}
		time.Sleep(quiet)
		assert.Equal(t, []string{b}, pending(w))
	})
}
