package vm

import (
	"io"
	"sync"
)

// MaxConsoleLog membatasi log konsol per VM di host. Job punya sudo di guest dan
// bisa membanjiri serial console; tanpa batas, satu job bisa memenuhi disk host.
const MaxConsoleLog = 16 << 20

// cappedWriter menulis sampai max byte, lalu membuang sisanya tanpa error supaya
// firecracker tidak terganggu (penulis pipe tetap jalan, hanya data yang dibuang).
type cappedWriter struct {
	mu        sync.Mutex
	w         io.Writer
	remaining int64
	truncated bool
}

func newCappedWriter(w io.Writer, max int64) *cappedWriter {
	return &cappedWriter{w: w, remaining: max}
}

func (c *cappedWriter) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := len(p)
	if c.remaining <= 0 {
		if !c.truncated {
			c.truncated = true
			_, _ = io.WriteString(c.w, "\n[sky-agent: log konsol dipotong, melewati batas]\n")
		}
		return n, nil
	}
	if int64(len(p)) > c.remaining {
		p = p[:c.remaining]
	}
	w, err := c.w.Write(p)
	c.remaining -= int64(w)
	if err != nil {
		return w, err
	}
	return n, nil
}
