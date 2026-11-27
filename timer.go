package main

import (
	"fmt"
	"math"
	"time"

	"github.com/lxn/walk"
)

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(math.Ceil(d.Seconds()))
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
}

func (a *App) startTimer(totalSec int) {
	a.mu.Lock()
	a.total = time.Duration(totalSec) * time.Second
	a.deadline = time.Now().Add(a.total)
	a.remaining = a.total
	a.paused = false
	done := make(chan struct{})
	a.timerDone = done
	a.mu.Unlock()

	a.lastLabel = ""
	a.ring.fraction = 1
	a.ring.label = formatDuration(a.total)
	a.ringWidget.Invalidate()
	a.pauseBtn.SetText("Пауза")

	go a.tickLoop(done)
}

func (a *App) tickLoop(done <-chan struct{}) {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			a.mu.Lock()
			paused := a.paused
			remaining := time.Until(a.deadline)
			a.mu.Unlock()
			if paused {
				continue
			}
			if remaining <= 0 {
				a.mw.Synchronize(func() { a.finish() })
				return
			}
			a.mw.Synchronize(func() { a.updateCountdown(remaining) })
		}
	}
}

func (a *App) updateCountdown(remaining time.Duration) {
	if remaining < 0 {
		remaining = 0
	}
	a.ring.fraction = float64(remaining) / float64(a.total)
	label := formatDuration(remaining)
	if label != a.lastLabel {
		a.ring.label = label
		a.lastLabel = label
	}
	a.ringWidget.Invalidate()

	if pi := a.mw.ProgressIndicator(); pi != nil {
		pi.SetTotal(uint32(a.total / time.Second))
		pi.SetCompleted(uint32((a.total - remaining) / time.Second))
		pi.SetState(walk.PINormal)
	}
}

func (a *App) togglePause() {
	a.mu.Lock()
	if a.paused {
		a.deadline = time.Now().Add(a.remaining)
		a.paused = false
		a.mu.Unlock()
		a.pauseBtn.SetText("Пауза")
		a.setTaskbarState(walk.PINormal)
	} else {
		a.remaining = time.Until(a.deadline)
		a.paused = true
		a.mu.Unlock()
		a.pauseBtn.SetText("Продолжить")
		a.setTaskbarState(walk.PIPaused)
	}
}

func (a *App) stopTimer() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.timerDone != nil {
		close(a.timerDone)
		a.timerDone = nil
	}
}

func (a *App) finish() {
	a.stopTimer()
	a.setTaskbarState(walk.PINoProgress)
	runCmd(a.cmd)
	a.mw.Close()
}

func (a *App) cancel() {
	a.stopTimer()
	a.setTaskbarState(walk.PINoProgress)
	a.mw.Close()
}

func (a *App) setTaskbarState(s walk.PIState) {
	if pi := a.mw.ProgressIndicator(); pi != nil {
		pi.SetState(s)
	}
}
