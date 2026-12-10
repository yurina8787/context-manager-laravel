package services

import (
	"sync"
	"time"
)

// FocusHighlight points the people watching a project at something an AI agent is talking about.
type FocusHighlight struct {
	ProjectSlug string    `json:"projectSlug"`
	DocID       string    `json:"docId"`
	View        string    `json:"view"`
	Targets     []string  `json:"targets"`
	Message     string    `json:"message"`
	TTLSeconds  int       `json:"ttlSeconds"`
	ActorName   string    `json:"actorName"`
	ExpiresAt   time.Time `json:"expiresAt"`
	IssuedAt    time.Time `json:"issuedAt"`
}

// focusBuffer is how many highlights a slow subscriber may fall behind before the oldest is dropped.
const focusBuffer = 16

// FocusBroker fans highlights out to the browsers following each project. It lives in this
// process only, so highlights reach browsers served by the same web server.
type FocusBroker struct {
	mu          sync.Mutex
	subscribers map[int64]map[chan FocusHighlight]struct{}
	latest      map[int64]FocusHighlight
}

func NewFocusBroker() *FocusBroker {
	return &FocusBroker{
		subscribers: map[int64]map[chan FocusHighlight]struct{}{},
		latest:      map[int64]FocusHighlight{},
	}
}

// Publish delivers the highlight to every subscriber of the project without waiting for any of them.
func (b *FocusBroker) Publish(projectID int64, highlight FocusHighlight) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.latest[projectID] = highlight
	for ch := range b.subscribers[projectID] {
		select {
		case ch <- highlight:
		default:
			// Drop one oldest event without blocking if the subscriber drained concurrently.
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- highlight:
			default:
			}
		}
	}
}

// SubscribeWithLatest subscribes to the project's highlights and snapshots the latest unexpired
// highlight under a single lock so no event is missed or delivered twice on connect.
func (b *FocusBroker) SubscribeWithLatest(projectID int64, now time.Time) (<-chan FocusHighlight, *FocusHighlight, func()) {
	ch := make(chan FocusHighlight, focusBuffer)

	b.mu.Lock()
	defer b.mu.Unlock()
	if b.subscribers[projectID] == nil {
		b.subscribers[projectID] = map[chan FocusHighlight]struct{}{}
	}
	b.subscribers[projectID][ch] = struct{}{}

	var current *FocusHighlight
	if highlight, ok := b.latest[projectID]; ok {
		if highlight.ExpiresAt.After(now) {
			copied := highlight
			current = &copied
		} else {
			delete(b.latest, projectID)
		}
	}

	var once sync.Once
	return ch, current, func() {
		once.Do(func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			delete(b.subscribers[projectID], ch)
			if len(b.subscribers[projectID]) == 0 {
				delete(b.subscribers, projectID)
			}
			close(ch)
		})
	}
}

// Subscribe returns a channel of the project's highlights and a function that ends the subscription.
func (b *FocusBroker) Subscribe(projectID int64) (<-chan FocusHighlight, func()) {
	ch, _, stop := b.SubscribeWithLatest(projectID, time.Time{})

	return ch, stop
}

// Latest returns the project's most recent highlight while it has not expired.
func (b *FocusBroker) Latest(projectID int64, now time.Time) (FocusHighlight, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	highlight, ok := b.latest[projectID]
	if ok && !highlight.ExpiresAt.After(now) {
		delete(b.latest, projectID)

		return FocusHighlight{}, false
	}

	return highlight, ok
}

// Subscribers reports how many browsers follow the project.
func (b *FocusBroker) Subscribers(projectID int64) int {
	b.mu.Lock()
	defer b.mu.Unlock()

	return len(b.subscribers[projectID])
}
