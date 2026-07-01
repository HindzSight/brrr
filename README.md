# brrr

A fast, minimal CLI internet speed test tool for Linux. Displays real-time download, upload, and ping measurements with live animated progress bars.

## Usage

Simply run:

```bash
brrr
```

The tool will:
1. Find the fastest speedtest server near you
2. Measure your ping latency
3. Perform a download speed test with live animation
4. Perform an upload speed test with live animation
5. Display final results

## Installation

Build and install to `~/.local/bin`:

```bash
make install
```

Then `brrr` will be available directly from your terminal (both directories are on PATH by default).

Alternatively, use:

```bash
go install .
```

This installs to `~/go/bin/brrr`.

## Features

- **Real-time animation**: Live Mbps display with animated progress bar
- **Peak tracking**: Shows the highest speed reached during each test
- **Auto-scaling**: Bar scale adapts to your connection speed
- **Clean output**: No noise — just results at the end
- **Ctrl+C friendly**: Gracefully interrupts with partial results
- **Non-TTY safe**: Degrades to plain text if piped/redirected

## Requirements

- Go 1.26 or later
- Internet connection
- Access to speedtest.net servers
