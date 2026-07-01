package liveline

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/charmbracelet/lipgloss"
)

type Phase int

const (
	PhaseServer Phase = iota
	PhasePing
	PhaseDownload
	PhaseUpload
	PhaseDone
)

type Stats struct {
	mu       sync.Mutex
	phase    Phase
	mbps     float64
	peak     float64
	pingMs   float64
	scaleMax float64
}

type Snapshot struct {
	Phase    Phase
	Mbps     float64
	Peak     float64
	PingMs   float64
	ScaleMax float64
}

func NewStats() *Stats {
	return &Stats{
		scaleMax: 50,
	}
}

func (s *Stats) SetRate(mbps float64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.mbps = mbps
	if mbps > s.peak {
		s.peak = mbps
	}

	// Auto-scale: keep scaleMax at least 15% above peak
	newMax := s.peak * 1.15
	if newMax > s.scaleMax {
		s.scaleMax = newMax
	}
}

func (s *Stats) SetPing(ms float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pingMs = ms
}

func (s *Stats) SetPhase(p Phase) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.phase = p
	// Reset peak on transition into Download/Upload
	if p == PhaseDownload || p == PhaseUpload {
		s.peak = 0
		s.mbps = 0
		s.scaleMax = 50
	}
}

func (s *Stats) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Snapshot{
		Phase:    s.phase,
		Mbps:     s.mbps,
		Peak:     s.peak,
		PingMs:   s.pingMs,
		ScaleMax: s.scaleMax,
	}
}

// Styles
var (
	styleGreen = lipgloss.NewStyle().Foreground(lipgloss.Color("2")).Bold(true)
	styleDim   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleGray  = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
)

// Render returns the current live-line display based on snapshot.
func Render(snap Snapshot, barWidth int) string {
	switch snap.Phase {
	case PhaseServer:
		return "Finding fastest server..."
	case PhasePing:
		if snap.PingMs == 0 {
			return "Measuring ping..."
		}
		return fmt.Sprintf("Ping: %.0f ms", snap.PingMs)
	case PhaseDownload:
		return renderMeter("Downloading", snap, barWidth)
	case PhaseUpload:
		return renderMeter("Uploading", snap, barWidth)
	default:
		return ""
	}
}

func renderMeter(label string, snap Snapshot, barWidth int) string {
	mbps := snap.Mbps
	peak := snap.Peak
	scaleMax := snap.ScaleMax

	// Prevent division by zero
	if scaleMax <= 0 {
		scaleMax = 50
	}

	// Calculate bar fill positions (as fractions of barWidth)
	currentPos := int(float64(barWidth) * mbps / scaleMax)
	if currentPos > barWidth {
		currentPos = barWidth
	}
	peakPos := int(float64(barWidth) * peak / scaleMax)
	if peakPos > barWidth {
		peakPos = barWidth
	}
	if peakPos < currentPos {
		peakPos = currentPos
	}

	// Build the bar with three zones: solid, ghost, empty
	bar := ""
	for i := 0; i < barWidth; i++ {
		if i < currentPos {
			// Solid green fill
			bar += styleGreen.Render("▓")
		} else if i < peakPos {
			// Ghost (peak-hold), dim gray
			bar += styleDim.Render("░")
		} else {
			// Empty, dots
			bar += styleDim.Render(".")
		}
	}

	// Format the meter line
	mbpsStr := styleGreen.Render(fmt.Sprintf("%6.2f", mbps))
	peakStr := styleDim.Render(fmt.Sprintf("peak %.2f", peak))

	return fmt.Sprintf("%-12s %s Mbps   %s   %s", label, mbpsStr, bar, peakStr)
}

// Ticker-based renderer
type Renderer struct {
	stats      *Stats
	barWidth   int
	stop       chan struct{}
	done       chan struct{}
	isTerminal bool
}

func NewRenderer(stats *Stats, barWidth int, isTerminal bool) *Renderer {
	return &Renderer{
		stats:      stats,
		barWidth:   barWidth,
		stop:       make(chan struct{}),
		done:       make(chan struct{}),
		isTerminal: isTerminal,
	}
}

func (r *Renderer) Start() {
	go r.run()
}

func (r *Renderer) Stop() {
	close(r.stop)
	<-r.done
}

func (r *Renderer) run() {
	defer close(r.done)

	if !r.isTerminal {
		// Non-TTY: don't render anything
		<-r.stop
		return
	}

	ticker := time.NewTicker(50 * time.Millisecond) // 20Hz
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			snap := r.stats.Snapshot()
			line := Render(snap, r.barWidth)
			// \r = carriage return, \x1b[0K = erase to end of line
			fmt.Fprintf(os.Stdout, "\r%s\x1b[0K", line)
		case <-r.stop:
			return
		}
	}
}

// ClearLine clears the current line and moves cursor to next.
func ClearLine() {
	fmt.Fprintf(os.Stdout, "\r\x1b[0K\n")
}

// HideCursor hides the terminal cursor.
func HideCursor() {
	fmt.Fprintf(os.Stdout, "\x1b[?25l")
}

// ShowCursor shows the terminal cursor.
func ShowCursor() {
	fmt.Fprintf(os.Stdout, "\x1b[?25h")
}

// PrintSummary prints the final speed test results.
func PrintSummary(downloadMbps, uploadMbps, pingMs float64) {
	green := lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	cyan := lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("8"))

	fmt.Printf("   Download   %s Mbps\n",
		green.Render(fmt.Sprintf("%.2f", downloadMbps)))
	fmt.Printf("   Upload     %s Mbps\n",
		cyan.Render(fmt.Sprintf("%.2f", uploadMbps)))
	fmt.Printf("   Ping       %s ms\n",
		dim.Render(fmt.Sprintf("%.0f", pingMs)))
}
