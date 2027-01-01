package realtime

import (
	"encoding/json"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// Hub fans out map-change events to SSE subscribers.
type Hub struct {
	mu      sync.RWMutex
	clients map[chan []byte]struct{}
	version atomic.Int64
}

func NewHub() *Hub {
	h := &Hub{clients: make(map[chan []byte]struct{})}
	h.version.Store(1)
	return h
}

func (h *Hub) Version() int64 {
	return h.version.Load()
}

func (h *Hub) SetVersion(v int64) {
	if v > 0 {
		h.version.Store(v)
	}
}

// Bump increments map version and notifies all listeners.
func (h *Hub) Bump(reason string) int64 {
	v := h.version.Add(1)
	payload, _ := json.Marshal(map[string]any{
		"type":    "map_changed",
		"version": v,
		"reason":  reason,
		"at":      time.Now().UTC().Format(time.RFC3339),
	})
	h.broadcast(payload)
	return v
}

func (h *Hub) broadcast(msg []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.clients {
		select {
		case ch <- msg:
		default:
			// slow client — drop this event; they still have version via next heartbeat/poll
		}
	}
}

func (h *Hub) subscribe() chan []byte {
	ch := make(chan []byte, 8)
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

func (h *Hub) unsubscribe(ch chan []byte) {
	h.mu.Lock()
	delete(h.clients, ch)
	h.mu.Unlock()
	close(ch)
}

// ServeSSE streams events. Clients should refetch /api/map on map_changed.
func (h *Hub) ServeSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch := h.subscribe()
	defer h.unsubscribe(ch)

	// hello + current version
	hello, _ := json.Marshal(map[string]any{
		"type":    "hello",
		"version": h.Version(),
	})
	writeSSE(w, flusher, "hello", hello)

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			writeSSE(w, flusher, "map_changed", msg)
		case <-ticker.C:
			ping, _ := json.Marshal(map[string]any{
				"type":    "ping",
				"version": h.Version(),
			})
			writeSSE(w, flusher, "ping", ping)
		}
	}
}

func writeSSE(w http.ResponseWriter, flusher http.Flusher, event string, data []byte) {
	_, _ = w.Write([]byte("event: " + event + "\n"))
	_, _ = w.Write([]byte("data: "))
	_, _ = w.Write(data)
	_, _ = w.Write([]byte("\n\n"))
	flusher.Flush()
}
