package cli

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"mlxpress/internal/engine"
)

type pullEvent struct {
	Event   string  `json:"event"` // start | progress | retry | done | cancelled | error
	ID      string  `json:"id"`
	Done    int64   `json:"done,omitempty"`
	Total   int64   `json:"total,omitempty"`
	Speed   float64 `json:"speed,omitempty"`
	Attempt int     `json:"attempt,omitempty"`
	Message string  `json:"message,omitempty"`
	Error   string  `json:"error,omitempty"`
}

func (cmd command) pull(id string, register bool) {
	pullFail := func(err error) {
		if cmd.jsonOut {
			cmd.emit(pullEvent{Event: "error", ID: id, Error: err.Error()})
			os.Exit(1)
		}
		cmd.fail(err)
	}
	d, err := engine.ModelDetail(id)
	if err != nil {
		pullFail(err)
	}
	total := d.TotalSize()
	have, _ := engine.BlobStats(id)
	if free := engine.FreeDisk(); free >= 0 && total-have > free {
		pullFail(fmt.Errorf("need %s, only %s free", fmtBytes(total-have), fmtBytes(free)))
	}
	// Keep all output on this goroutine, including retries from a fast failure.
	retries := make(chan pullEvent, engine.MaxAttempts)
	onRetry := func(attempt int, err error) {
		retries <- pullEvent{Event: "retry", ID: id, Attempt: attempt, Error: err.Error()}
	}
	dl, err := engine.StartDownload(id, total, onRetry)
	if err != nil {
		pullFail(err)
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)

	interval := 10 * time.Second
	if cmd.jsonOut {
		interval = time.Second
		cmd.emit(pullEvent{Event: "start", ID: id, Done: dl.StartBytes, Total: total})
	} else {
		cmd.printf("Downloading %s (%s)\n", id, fmtBytes(total))
	}
	tk := time.NewTicker(interval)
	defer tk.Stop()
	for {
		select {
		case <-sig:
			dl.Cancel()
			_ = dl.Wait()
			if cmd.jsonOut {
				cmd.emit(pullEvent{Event: "cancelled", ID: id})
			} else {
				cmd.println("\nCancelled. Partial files kept; run pull again to resume.")
			}
			os.Exit(130)
		case retry := <-retries:
			if cmd.jsonOut {
				cmd.emit(retry)
			} else {
				cmd.printf("  %s — retrying (attempt %d/%d)\n", retry.Error, retry.Attempt, engine.MaxAttempts)
			}
		case err := <-dl.Done():
			if errors.Is(err, engine.ErrCancelled) {
				os.Exit(130)
			}
			if err != nil {
				pullFail(err)
			}
			msg := "Download complete."
			if register {
				m, err := engine.RegisterLocal(id)
				if err != nil {
					pullFail(fmt.Errorf("downloaded, but OpenCode registration failed: %w", err))
				}
				msg = m
			}
			if cmd.jsonOut {
				cmd.emit(pullEvent{Event: "done", ID: id, Done: total, Total: total, Message: msg})
			} else {
				cmd.println(msg)
			}
			return
		case <-tk.C:
			b, speed := dl.Progress()
			if cmd.jsonOut {
				cmd.emit(pullEvent{Event: "progress", ID: id, Done: b, Total: total, Speed: speed})
			} else {
				cmd.printf("  %s / %s  %s  %s/s  ETA %s\n", fmtBytes(b), fmtBytes(total), pct(b, total), fmtBytes(int64(speed)), eta(total-b, speed))
			}
		}
	}
}
