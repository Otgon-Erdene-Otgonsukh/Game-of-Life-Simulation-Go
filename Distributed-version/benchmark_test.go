package main

import (
	"fmt"
	"os"
	"testing"

	"uk.ac.bris.cs/gameoflife/gol"
)

func BenchmarkDist(b *testing.B) {
	os.Stdout = nil // Disable all program output apart from benchmark results

	p := gol.Params{
		Turns:       1000,
		ImageWidth:  512,
		ImageHeight: 512,
	}
	name := fmt.Sprintf("%dx%dx%d", p.ImageHeight, p.ImageWidth, p.Turns)
	b.Run(name, func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			events := make(chan gol.Event)
			go gol.Run(p, events, nil)
			for range events {

			}
		}
		nanoSec := float64(b.Elapsed().Nanoseconds()) / float64(b.N)
		b.ReportMetric(nanoSec/1e9, "sec/op")
	})
}
