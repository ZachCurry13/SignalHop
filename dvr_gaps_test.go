package main

import "testing"

func TestGapTotal(t *testing.T) {
	times := []float64{10, 10.03, 10.07, 30, 30.03, 31, 31.2, 31.1, 95}
	if got := gapTotal(times); got != (30-10.07)+(95-31.1) {
		t.Fatalf("gapTotal = %v", got)
	}
	if gapTotal([]float64{1, 2, 3, 9.9}) != 0 {
		t.Fatal("short pauses are not gaps")
	}
}
