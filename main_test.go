package main

import (
	"os"
	"syscall"
	"testing"
)

type unknownSignal struct{}

func (unknownSignal) String() string { return "unknown" }
func (unknownSignal) Signal()        {}

func TestExitCodeForSignal(t *testing.T) {
	tests := []struct {
		name string
		sig  os.Signal
		want int
	}{
		{name: "interrupt", sig: os.Interrupt, want: 130},
		{name: "terminate", sig: syscall.SIGTERM, want: 143},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := exitCodeForSignal(0, tt.sig); got != tt.want {
				t.Errorf("exitCodeForSignal(0, %v) = %d, want %d", tt.sig, got, tt.want)
			}
		})
	}
}

func TestExitCodeForSignalPreservesCodeForUnknownSignal(t *testing.T) {
	if got := exitCodeForSignal(7, unknownSignal{}); got != 7 {
		t.Errorf("exitCodeForSignal(7, unknown) = %d, want 7", got)
	}
}
