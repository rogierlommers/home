package service

import (
	"testing"
	"time"

	"home/internal/docker"
)

func TestCPUTrackerMeasuresBetweenReadings(t *testing.T) {
	var tracker cpuTracker
	start := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	sample := func(n uint64) docker.CPUSample {
		return docker.CPUSample{ContainerUsage: n * 100, SystemUsage: n * 1000, CPUs: 2}
	}

	if got := tracker.percent("a", sample(1), start); got != nil {
		t.Fatalf("first reading = %v, want no CPU usage yet", *got)
	}
	got := tracker.percent("a", sample(2), start.Add(time.Second))
	if got == nil || *got != 20 {
		t.Fatalf("second reading = %v, want 20", got)
	}

	// A reading right after another reuses its rate and keeps its baseline.
	busy := docker.CPUSample{ContainerUsage: 1000, SystemUsage: 2100, CPUs: 2}
	if got := tracker.percent("a", busy, start.Add(time.Second+cpuMinWindow/2)); got == nil || *got != 20 {
		t.Fatalf("reading inside the minimum window = %v, want the previous 20", got)
	}
	got = tracker.percent("a", sample(3), start.Add(2*time.Second))
	if got == nil || *got != 20 {
		t.Fatalf("third reading = %v, want 20 measured from the second", got)
	}

	// After a long gap the old baseline is stale.
	late := start.Add(2*time.Second + cpuMaxWindow + time.Second)
	if got := tracker.percent("a", sample(9), late); got != nil {
		t.Fatalf("reading after a long gap = %v, want no CPU usage", *got)
	}
	if got := tracker.percent("a", sample(10), late.Add(time.Second)); got == nil || *got != 20 {
		t.Fatalf("reading after the gap recovered = %v, want 20", got)
	}

	// A stopped container loses its baseline.
	tracker.forget(map[string]bool{"b": true})
	if got := tracker.percent("a", sample(11), late.Add(2*time.Second)); got != nil {
		t.Fatalf("reading after forget = %v, want no CPU usage", *got)
	}
}
