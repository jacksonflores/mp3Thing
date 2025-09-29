package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"strings"
	"time"

	"github.com/hajimehoshi/go-mp3"
)

func main() {
	s := time.Now()
	defer func() {
		fmt.Printf("runtime: %fs", time.Since(s).Seconds())
	}()
	f, err := os.Open("tst.mp3")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	d, err := mp3.NewDecoder(f)
	if err != nil {
		log.Fatal(err)
	}

	var buf bytes.Buffer
	_, err = io.Copy(&buf, d)
	if err != nil {
		log.Fatal(err)
	}

	b := buf.Bytes()
	samples := make([]int16, len(b)/2)
	err = binary.Read(bytes.NewReader(b), binary.LittleEndian, &samples)
	if err != nil {
		log.Fatal(err)
	}

	numSamples := len(samples)
	sampleRate := d.SampleRate()
	channels := 2

	numFrames := numSamples / channels
	durationSec := float64(numFrames) / float64(sampleRate)

	fmt.Printf("total samples: %d\n", numSamples)
	fmt.Printf("sample rate: %d\n", sampleRate)
	fmt.Printf("channels: %d\n", channels)
	fmt.Printf("frames (numSamples / channels): %d\n", numFrames)
	fmt.Printf("mp3  duration (numFrames / sampleRate): %.2fs\n", durationSec)

	normalized := make([]float64, len(samples))
	for i, v := range samples {
		normalized[i] = float64(v) / 32768.0 // normalizes each value to -1 <= x <= 1
	}

	normalMono := toMono(normalized, channels)
	bins := intervalLoudness(normalMono, 100)

	PrintASCIIWave(bins, 200)
	err = WriteWaveformSVG("out.svg", bins, 1000, 500)
	if err != nil {
		log.Fatal(err)
	}
}

func toMono(samples []float64, channels int) []float64 {
	if channels <= 1 {
		return samples
	}

	frames := len(samples) / channels
	mono := make([]float64, frames)

	for i := range frames {
		sum := 0.0

		for c := range channels {
			sum += samples[i*channels+c]
		}
		mono[i] = sum / float64(channels)
	}

	return mono
}

func intervalLoudness(mono []float64, intervals int) []float64 {
	n := len(mono)
	if n == 0 || intervals <= 0 {
		return nil
	}

	out := make([]float64, intervals)
	framesPerInt := float64(n) / float64(intervals)

	for i := range intervals {
		start := int(math.Floor(float64(i)) * framesPerInt)
		end := int(math.Floor(float64(i+1)) * framesPerInt)

		end = min(end, n)

		sum := 0.0

		// range over each frame in current interval
		for f := start; f < end; f++ {
			val := mono[f]
			sum += val * val
		}

		meanVol := sum / float64(end-start)
		z := math.Sqrt(meanVol)

		out[i] = z
	}

	return out
}

// bins are 0..1 (RMS or peak)
func PrintASCIIWave(bins []float64, width int) {
	if width <= 0 {
		width = len(bins)
	}
	// simple resample to terminal width (nearest neighbor)
	row := make([]float64, width)
	for x := 0; x < width; x++ {
		src := int(float64(x) / float64(width) * float64(len(bins)))
		if src >= len(bins) {
			src = len(bins) - 1
		}
		row[x] = bins[src]
	}
	var sb strings.Builder
	for _, v := range row {
		switch {
		case v > 0.75:
			sb.WriteRune('█')
		case v > 0.50:
			sb.WriteRune('▓')
		case v > 0.25:
			sb.WriteRune('▒')
		case v > 0.10:
			sb.WriteRune('░')
		default:
			sb.WriteRune(' ')
		}
	}
	fmt.Println(sb.String())
}

// Draw vertical lines centered on midline (classic waveform).
func WriteWaveformSVG(path string, bins []float64, width, height int) error {
	if len(bins) == 0 || width <= 0 || height <= 0 {
		return fmt.Errorf("invalid params")
	}
	var sb strings.Builder
	bg := "#000000"
	fg := "#ffffff"

	sb.WriteString(fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">`,
		width, height, width, height,
	))
	sb.WriteString(fmt.Sprintf(`<rect width="%d" height="%d" fill="%s"/>`, width, height, bg))

	midY := height / 2
	maxHalf := float64(height) * 0.9 / 2.0 // 10% padding
	xStep := float64(width) / float64(len(bins))

	sb.WriteString(fmt.Sprintf(`<g stroke="%s" stroke-width="1">`, fg))
	for i, v := range bins {
		if v < 0 {
			v = 0
		}
		if v > 1 {
			v = 1
		}
		h := int(v * maxHalf)
		x := int(math.Round(float64(i) * xStep))
		y1 := midY - h
		y2 := midY + h
		sb.WriteString(fmt.Sprintf(`<line x1="%d" y1="%d" x2="%d" y2="%d"/>`, x, y1, x, y2))
	}
	sb.WriteString(`</g></svg>`)
	return os.WriteFile(path, []byte(sb.String()), 0o644)
}
