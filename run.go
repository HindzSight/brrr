package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"brrr/internal/liveline"
	"github.com/showwin/speedtest-go/speedtest"
	"golang.org/x/term"
)

func run() int {
	// Check if stdout is a terminal
	isTerminal := term.IsTerminal(int(os.Stdout.Fd()))

	// Get terminal size for bar width
	barWidth := 32
	if isTerminal {
		w, _, err := term.GetSize(int(os.Stdout.Fd()))
		if err == nil && w > 50 {
			// Estimate bar width based on terminal width
			// Reserve space for label (12), Mbps (10), bar, peak label (20)
			barWidth = w - 50
			if barWidth < 16 {
				barWidth = 16
			}
			if barWidth > 64 {
				barWidth = 64
			}
		}
	}

	// Setup signal handling
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Initialize stats tracker and renderer
	stats := liveline.NewStats()
	renderer := liveline.NewRenderer(stats, barWidth, isTerminal)

	// Hide cursor and set up restoration
	if isTerminal {
		liveline.HideCursor()
	}
	defer func() {
		if isTerminal {
			liveline.ShowCursor()
		}
	}()

	// Start the renderer
	renderer.Start()
	defer renderer.Stop()

	// Fetch servers
	stats.SetPhase(liveline.PhaseServer)
	client := speedtest.New()
	servers, err := client.FetchServers()
	if err != nil {
		fmt.Fprintf(os.Stderr, "\x1b[31mError fetching servers: %v\x1b[0m\n", err)
		return 1
	}

	if len(servers) == 0 {
		fmt.Fprintf(os.Stderr, "\x1b[31mNo usable speedtest servers found\x1b[0m\n")
		return 1
	}

	// Find closest server
	targets, err := servers.FindServer([]int{})
	if err != nil || len(targets) == 0 {
		fmt.Fprintf(os.Stderr, "\x1b[31mError finding server: %v\x1b[0m\n", err)
		return 1
	}

	server := targets[0]

	// Ping test
	stats.SetPhase(liveline.PhasePing)
	pingErr := server.PingTestContext(ctx, func(latency time.Duration) {
		stats.SetPing(latency.Seconds() * 1000)
	})
	if pingErr != nil {
		return handleTestError(pingErr, stats, isTerminal)
	}

	// Download test
	stats.SetPhase(liveline.PhaseDownload)
	client.SetCallbackDownload(func(downRate speedtest.ByteRate) {
		stats.SetRate(downRate.Mbps())
	})
	dlErr := server.DownloadTestContext(ctx)
	if dlErr != nil {
		return handleTestError(dlErr, stats, isTerminal)
	}

	// Upload test
	stats.SetPhase(liveline.PhaseUpload)
	client.SetCallbackUpload(func(upRate speedtest.ByteRate) {
		stats.SetRate(upRate.Mbps())
	})
	ulErr := server.UploadTestContext(ctx)
	if ulErr != nil {
		return handleTestError(ulErr, stats, isTerminal)
	}

	// Stop renderer before printing summary
	stats.SetPhase(liveline.PhaseDone)

	// Clear the live line and print summary
	if isTerminal {
		liveline.ClearLine()
	}

	liveline.PrintSummary(
		server.DLSpeed.Mbps(),
		server.ULSpeed.Mbps(),
		stats.Snapshot().PingMs,
	)

	return 0
}

func handleTestError(err error, stats *liveline.Stats, isTerminal bool) int {
	snap := stats.Snapshot()
	if errors.Is(err, context.Canceled) {
		if isTerminal {
			liveline.ClearLine()
		}
		fmt.Println("Interrupted.")
		return 130 // Standard SIGINT exit code
	}

	if isTerminal {
		liveline.ClearLine()
	}
	fmt.Fprintf(os.Stderr, "\x1b[31mInterrupted before completion — partial results:\x1b[0m\n")
	if snap.PingMs > 0 {
		fmt.Fprintf(os.Stderr, "   Ping: %.0f ms\n", snap.PingMs)
	}
	if snap.Mbps > 0 {
		switch snap.Phase {
		case liveline.PhaseDownload:
			fmt.Fprintf(os.Stderr, "   Download: %.2f Mbps (partial)\n", snap.Mbps)
		case liveline.PhaseUpload:
			fmt.Fprintf(os.Stderr, "   Upload: %.2f Mbps (partial)\n", snap.Mbps)
		}
	}
	fmt.Fprintf(os.Stderr, "   Error: %v\n", err)
	return 1
}
