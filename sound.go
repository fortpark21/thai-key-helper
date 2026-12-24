package main

import (
	"bytes"
	"encoding/binary"
	"math"
)

// clicks holds one short WAV per volume level. They stay referenced for the
// whole run because Windows plays them asynchronously from this memory.
var clicks = [3][]byte{makeClick(0.03), makeClick(0.08), makeClick(0.2)}

func makeClick(volume float64) []byte {
	const rate, toneN, totalN = 44100, 2200, 3500 // 50 ms tone, then silence
	pcm := make([]int16, totalN)
	for i := 0; i < toneN; i++ {
		t := float64(i) / rate
		attack := math.Min(1, t/0.002)
		release := math.Min(1, float64(toneN-i)/300)
		pcm[i] = int16(32767 * volume * attack * release * math.Exp(-t*70) * math.Sin(2*math.Pi*950*t))
	}
	var b bytes.Buffer
	w := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	w(uint32(36 + totalN*2))
	b.WriteString("WAVEfmt ")
	w(uint32(16))
	w([]uint16{1, 1})
	w([]uint32{rate, rate * 2})
	w([]uint16{2, 16})
	b.WriteString("data")
	w(uint32(totalN * 2))
	w(pcm)
	return b.Bytes()
}
