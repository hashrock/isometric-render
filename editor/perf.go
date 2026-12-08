package editor

import (
	"log"
	"os"
	"strconv"
	"time"
)

// With ISOFORGE_PERF set, the viewport logs how many frames it drew each
// two seconds, and how long the slowest gap between two was.
var perfOn = os.Getenv("ISOFORGE_PERF") != ""

// perfRepeat is how many times the viewport draws its picture a frame:
// ISOFORGE_PERF=n draws it n times, to weigh the shader by.
var perfRepeat = max(1, perfAtoi(os.Getenv("ISOFORGE_PERF")))

func perfAtoi(v string) int {
	n, _ := strconv.Atoi(v)
	return n
}

type perfMeter struct {
	start, last time.Time
	n           int
	worst       time.Duration
}

func (m *perfMeter) frame(what string) {
	if !perfOn {
		return
	}
	now := time.Now()
	if m.start.IsZero() {
		m.start, m.last = now, now
		return
	}
	m.n++
	m.worst = max(m.worst, now.Sub(m.last))
	m.last = now
	if el := now.Sub(m.start); el >= 2*time.Second {
		log.Printf("perf %s: %.1f fps, slowest frame %.1fms", what, float64(m.n)/el.Seconds(), float64(m.worst.Microseconds())/1000)
		m.start, m.n, m.worst = now, 0, 0
	}
}
