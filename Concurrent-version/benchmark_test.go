package main

import (
	"fmt"
	"os"
	"testing"

	"uk.ac.bris.cs/gameoflife/gol"
)

const benchLength = 1000

func BenchmarkGol(b *testing.B) {
	for threads := 1; threads <= 16; threads++ {
		os.Stdout = nil // Disable all program output apart from benchmark results
		p := gol.Params{
			Turns:       benchLength,
			Threads:     threads,
			ImageWidth:  512,
			ImageHeight: 512,
		}
		name := fmt.Sprintf("%dx%dx%d-%d", p.ImageWidth, p.ImageHeight, p.Turns, p.Threads)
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
}

func BenchmarkTotal(b *testing.B) {
	images := []int{16, 64, 128, 256, 512}

	for threads := 1; threads <= 16; threads++ {
		for i := 0; i < len(images); i++ {
			os.Stdout = nil // Disable all program output apart from benchmark results
			p := gol.Params{
				Turns:       benchLength,
				Threads:     threads,
				ImageWidth:  images[i],
				ImageHeight: images[i],
			}
			name := fmt.Sprintf("%dx%dx%d-%d", p.ImageWidth, p.ImageHeight, p.Turns, p.Threads)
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
	}
}
