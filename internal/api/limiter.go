package api

import (
	"net"
	"net/http"
	"sync"
	"time"
)

const DefaultPeerCap = 10000

// TCPPeer returns only the network address supplied by the TCP connection.
// Forwarding headers are intentionally ignored because this deployment has no
// trusted-proxy configuration.
func TCPPeer(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		return host
	}
	return remoteAddr
}

// PeerLimiter is an in-memory rolling-window limiter. It stores raw peer keys
// only for this process lifetime and bounds both event and peer retention.
type PeerLimiter struct {
	mu        sync.Mutex
	limit     int
	peerCap   int
	window    time.Duration
	now       func() time.Time
	entries   map[string]*peerBucket
	lastSweep time.Time
	nextID    uint64
}

type peerBucket struct {
	events   []limitEvent
	lastSeen time.Time
}

type limitEvent struct {
	id uint64
	at time.Time
}

func NewPeerLimiter(limit int, window time.Duration, now func() time.Time) *PeerLimiter {
	return &PeerLimiter{
		limit: limit, peerCap: DefaultPeerCap, window: window, now: now,
		entries: make(map[string]*peerBucket),
	}
}

// WithPeerCap bounds distinct raw TCP peer keys retained by this limiter.
func (l *PeerLimiter) WithPeerCap(capacity int) *PeerLimiter {
	l.mu.Lock()
	defer l.mu.Unlock()
	if capacity > 0 {
		l.peerCap = capacity
	}
	return l
}

// Reserve records a pending request and returns a release function. Failed or
// invalid operations call release; successful operations retain the event.
func (l *PeerLimiter) Reserve(request *http.Request) (release func(), allowed bool, retrySeconds int) {
	peer := TCPPeer(request.RemoteAddr)
	now := l.now()
	cutoff := now.Add(-l.window)

	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune(cutoff, now)

	bucket := l.entries[peer]
	if bucket == nil {
		if len(l.entries) >= l.peerCap {
			return func() {}, false, 1
		}
		bucket = &peerBucket{}
		l.entries[peer] = bucket
	}
	first := 0
	for first < len(bucket.events) && !bucket.events[first].at.After(cutoff) {
		first++
	}
	if first > 0 {
		bucket.events = append([]limitEvent(nil), bucket.events[first:]...)
	}
	bucket.lastSeen = now
	if len(bucket.events) >= l.limit {
		return func() {}, false, retryAfter(bucket.events[0].at.Add(l.window), now)
	}

	l.nextID++
	id := l.nextID
	bucket.events = append(bucket.events, limitEvent{id: id, at: now})

	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			defer l.mu.Unlock()
			current := l.entries[peer]
			if current == nil {
				return
			}
			for i := range current.events {
				if current.events[i].id == id {
					current.events = append(current.events[:i], current.events[i+1:]...)
					break
				}
			}
			if len(current.events) == 0 {
				delete(l.entries, peer)
			}
		})
	}, true, 0
}

// Allow is retained for endpoints that can commit a request immediately.
func (l *PeerLimiter) Allow(request *http.Request) (bool, int) {
	_, allowed, wait := l.Reserve(request)
	return allowed, wait
}

func (l *PeerLimiter) prune(cutoff, now time.Time) {
	if !l.lastSweep.IsZero() && now.Sub(l.lastSweep) < l.window {
		return
	}
	for key, bucket := range l.entries {
		if bucket == nil || len(bucket.events) == 0 || !bucket.lastSeen.After(cutoff) {
			delete(l.entries, key)
		}
	}
	l.lastSweep = now
}

func retryAfter(until, now time.Time) int {
	seconds := int((until.Sub(now) + time.Second - 1) / time.Second)
	if seconds < 1 {
		return 1
	}
	return seconds
}
