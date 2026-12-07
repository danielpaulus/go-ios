package tunnel

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const testRsdPort = 58783

// enterAsync enters the gate on its own goroutine and sends the func that ends the turn once it got it.
func enterAsync(g *rsdGate, port uint32) <-chan func() {
	entered := make(chan func(), 1)
	go func() {
		if leave, ok := g.enter(port); ok {
			entered <- leave
		}
	}()
	return entered
}

func requireEntered(t *testing.T, entered <-chan func(), what string) func() {
	t.Helper()
	select {
	case leave := <-entered:
		return leave
	case <-time.After(time.Second):
		t.Fatalf("%s did not get through", what)
		return nil
	}
}

func requireWaiting(t *testing.T, entered <-chan func(), what string) {
	t.Helper()
	select {
	case <-entered:
		t.Fatalf("%s got through while the gate was taken", what)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestRsdGateLetsOneRsdConnectionThroughAtATime(t *testing.T) {
	g := newRsdGate(testRsdPort, time.Minute, nil)
	leaveFirst, ok := g.enter(testRsdPort)
	if !ok {
		t.Fatal("first RSD connection did not get through")
	}

	second := enterAsync(g, testRsdPort)
	requireWaiting(t, second, "second RSD connection")

	leaveFirst()
	requireEntered(t, second, "second RSD connection")()
}

func TestRsdGateNeverOverlapsConcurrentRsdConnections(t *testing.T) {
	g := newRsdGate(testRsdPort, time.Minute, nil)
	start := make(chan struct{})
	var inside atomic.Int32
	var overlapped atomic.Bool
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			leave, _ := g.enter(testRsdPort)
			defer leave()
			if inside.Add(1) > 1 {
				overlapped.Store(true)
			}
			time.Sleep(time.Millisecond)
			inside.Add(-1)
		}()
	}
	close(start)
	wg.Wait()

	if overlapped.Load() {
		t.Fatal("two RSD connections were through the gate at once")
	}
}

func TestRsdGateDoesNotHoldBackOtherPorts(t *testing.T) {
	g := newRsdGate(testRsdPort, time.Minute, nil)
	leaveRsd, _ := g.enter(testRsdPort)
	defer leaveRsd()

	first := enterAsync(g, 49231)
	second := enterAsync(g, 49231)
	leaveFirst := requireEntered(t, first, "first service connection")
	leaveSecond := requireEntered(t, second, "second service connection")
	leaveFirst()
	leaveSecond()
}

func TestRsdGateHoldCapLetsTheNextConnectionThrough(t *testing.T) {
	g := newRsdGate(testRsdPort, 5*time.Millisecond, nil)
	leaveFirst, _ := g.enter(testRsdPort)
	// From here on a turn only ends when it is left.
	g.holdCap = time.Minute

	second := enterAsync(g, testRsdPort)
	leaveSecond := requireEntered(t, second, "RSD connection after the long-lived one")

	// Leaving after the cap must not end the second connection's turn.
	leaveFirst()
	third := enterAsync(g, testRsdPort)
	requireWaiting(t, third, "third RSD connection")

	leaveSecond()
	requireEntered(t, third, "third RSD connection")()
}

func TestRsdGateGivesUpWhenTheTunnelCloses(t *testing.T) {
	closed := make(chan struct{})
	g := newRsdGate(testRsdPort, time.Minute, closed)
	leaveFirst, _ := g.enter(testRsdPort)
	defer leaveFirst()

	result := make(chan bool, 1)
	go func() {
		_, ok := g.enter(testRsdPort)
		result <- ok
	}()
	close(closed)

	select {
	case ok := <-result:
		if ok {
			t.Fatal("RSD connection got through after the tunnel closed, want it to give up")
		}
	case <-time.After(time.Second):
		t.Fatal("RSD connection kept waiting after the tunnel closed")
	}
}
