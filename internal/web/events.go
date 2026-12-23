package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// eventPoll atomik karena goroutine hub hidup lebih lama dari test yang mengubahnya.
var eventPoll atomic.Int64

func init() { eventPoll.Store(int64(2 * time.Second)) }

// hub membandingkan sidik jari data tiap eventPoll selama ada pelanggan SSE
// (tanpa pelanggan tidak ada query sama sekali) dan menyiarkan topik yang berubah.
type hub struct {
	mu      sync.Mutex
	subs    map[chan []string]struct{}
	running bool
}

func (h *hub) subscribe(c *Console) (chan []string, func()) {
	ch := make(chan []string, 4)
	h.mu.Lock()
	if h.subs == nil {
		h.subs = map[chan []string]struct{}{}
	}
	h.subs[ch] = struct{}{}
	if !h.running {
		h.running = true
		go h.loop(c)
	}
	h.mu.Unlock()
	return ch, func() { h.mu.Lock(); delete(h.subs, ch); h.mu.Unlock() }
}

func (h *hub) loop(c *Console) {
	var last map[string]string
	for {
		time.Sleep(time.Duration(eventPoll.Load()))
		h.mu.Lock()
		if len(h.subs) == 0 {
			h.running = false
			h.mu.Unlock()
			return
		}
		h.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		fp, err := c.A.Fingerprint(ctx)
		cancel()
		if err != nil {
			continue
		}
		var changed []string
		for k, v := range fp {
			if last != nil && last[k] != v {
				changed = append(changed, k)
			}
		}
		last = fp
		if len(changed) == 0 {
			continue
		}
		sort.Strings(changed)
		c.Cache.Bump(changed...) // sebelum disiarkan, supaya browser tidak memuat ulang data lama
		h.mu.Lock()
		for ch := range h.subs {
			select {
			case ch <- changed:
			default: // klien lambat: lewati; polling cadangan di browser menyusul
			}
		}
		h.mu.Unlock()
	}
}

// events: aliran Server-Sent Events. Setiap pesan "change" berisi daftar topik yang
// berubah; browser memuat ulang data topik itu. Ping tiap 20 detik menjaga koneksi
// melewati reverse proxy.
func (c *Console) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		jsonErr(w, http.StatusInternalServerError, "streaming tidak didukung")
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{}) // lepas dari WriteTimeout server
	hd := w.Header()
	hd.Set("Content-Type", "text/event-stream")
	hd.Set("X-Accel-Buffering", "no")
	fmt.Fprint(w, "retry: 3000\n\n")
	fl.Flush()
	ch, done := c.hub.subscribe(c)
	defer done()
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case topics := <-ch:
			b, _ := json.Marshal(topics)
			fmt.Fprintf(w, "event: change\ndata: %s\n\n", b)
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
		}
		fl.Flush()
	}
}
