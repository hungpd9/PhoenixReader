package tts

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/bits"
	"strings"
	"time"
)

// Pure-Go implementation of Microsoft Edge Read Aloud Sec-MS-GEC v2 token
// (CS64 + custom-salted SHA-256) matching edge-tts v7.3+.

var sha256Initial = [8]uint32{
	0x6A09E667, 0xBB67AE85, 0x3C6EF372, 0xA54FF53A,
	0x510E527F, 0x9B05688C, 0x1F83D9AB, 0x5BE0CD19,
}

var sha256StateInit = [8]uint32{
	0xFD9FBEA2, 0x91243CE7, 0xBE499094, 0xCD2E1E0A,
	0x6C006F49, 0x04BD35AB, 0xFEB0A7E4, 0x03EFFBD2,
}

var sha256ScheduleInit = [14]uint32{
	0xEB24BF9E, 0x1558691F, 0xA0C09EE2, 0x0CFA32BA,
	0xA622EE8C, 0xD1DD9491, 0xC0DD25A0, 0xF9E70AB6,
	0xF0C31573, 0x7058CE4E, 0x7188E606, 0x00E5AB33,
	0xD258B060, 0x72766564,
}

var sha256RoundConstants = [64]uint32{
	0x428A2F98, 0x71374491, 0xB5C0FBCF, 0xE9B5DBA5,
	0x3956C25B, 0x59F111F1, 0x923F82A4, 0xAB1C5ED5,
	0xD807AA98, 0x12835B01, 0x243185BE, 0x550C7DC3,
	0x72BE5D74, 0x80DEB1FE, 0x9BDC06A7, 0xC19BF174,
	0xE49B69C1, 0xEFBE4786, 0x0FC19DC6, 0x240CA1CC,
	0x2DE92C6F, 0x4A7484AA, 0x5CB0A9DC, 0x76F988DA,
	0x983E5152, 0xA831C66D, 0xB00327C8, 0xBF597FC7,
	0xC6E00BF3, 0xD5A79147, 0x06CA6351, 0x14292967,
	0x27B70A85, 0x2E1B2138, 0x4D2C6DFC, 0x53380D13,
	0x650A7354, 0x766A0ABB, 0x81C2C92E, 0x92722C85,
	0xA2BFE8A1, 0xA81A664B, 0xC24B8B70, 0xC76C51A3,
	0xD192E819, 0xD6990624, 0xF40E3585, 0x106AA070,
	0x19A4C116, 0x1E376C08, 0x2748774C, 0x34B0BCB5,
	0x391C0CB3, 0x4ED8AA4A, 0x5B9CCA4F, 0x682E6FF3,
	0x748F82EE, 0x78A5636F, 0x84C87814, 0x8CC70208,
	0x90BEFFFA, 0xA4506CEB, 0xBEF9A3F7, 0xC67178F2,
}

const (
	sha256Adjustment       uint32 = 0xC9DC06A7
	sha256Sigma0Adjustment uint32 = 0x059C0B80
	sha256Sigma1Adjustment uint32 = 0x000B92C0
	cs64Factor             uint32 = 0x82893933
	cs64Adjustment0        uint32 = 0xF2F90B1A
	cs64Adjustment1        uint32 = 0x0B1A0000
)

var cs64Coefficients = [14][2]uint32{
	{0xE82E91B1, 0xB32700D0},
	{0x44DE24C6, 0x88DFF51D},
	{0x3BEB65BC, 0x29514038},
	{0xC89C5933, 0xB328CBDF},
	{0x8D1EC211, 0xD405B4D5},
	{0x314EF5D5, 0x26E55F3C},
	{0xE92491B1, 0x607801C6},
	{0xF0A5B9D5, 0x82B2C1FB},
	{0x06064CF3, 0xFA51A3DA},
	{0xDA79FA60, 0x207CC464},
	{0xBED20560, 0x3C3C74F3},
	{0x89F9C9F8, 0xD2D14B61},
	{0x35FA38C6, 0xBB04A2C1},
	{0xCB49E3C6, 0xC5626167},
}

func rol16(v uint32) uint32 { return bits.RotateLeft32(v, 16) }

func sigma0(v uint32) uint32 {
	return bits.RotateLeft32(v, -7) ^ bits.RotateLeft32(v, -18) ^ (v >> 3)
}

func sigma1(v uint32) uint32 {
	return bits.RotateLeft32(v, -17) ^ bits.RotateLeft32(v, -19) ^ (v >> 10)
}

func bigSigma0(v uint32) uint32 {
	return bits.RotateLeft32(v, -2) ^ bits.RotateLeft32(v, -13) ^ bits.RotateLeft32(v, -22)
}

func bigSigma1(v uint32) uint32 {
	return bits.RotateLeft32(v, -6) ^ bits.RotateLeft32(v, -11) ^ bits.RotateLeft32(v, -25)
}

func expandSchedule(w *[64]uint32, start int) {
	for i := start; i < 64; i++ {
		w[i] = sigma1(w[i-2]) + w[i-7] + sigma0(w[i-15]) + w[i-16]
	}
}

func sha256Rounds(state [8]uint32, w *[64]uint32, firstRound int) [8]uint32 {
	a, b, c, d, e, f, g, h := state[0], state[1], state[2], state[3], state[4], state[5], state[6], state[7]
	for i := firstRound; i < 64; i++ {
		k := sha256RoundConstants[i]
		if firstRound == 14 && i == 14 {
			k = sha256Adjustment
		}
		t1 := h + bigSigma1(e) + (g ^ (e & (f ^ g))) + k + w[i]
		t2 := bigSigma0(a) + ((a & b) | (c & (a | b)))
		h = g
		g = f
		f = e
		e = d + t1
		d = c
		c = b
		b = a
		a = t1 + t2
	}
	return [8]uint32{a, b, c, d, e, f, g, h}
}

func sha256InitV2(prefix7 []byte) [8]uint32 {
	var w [64]uint32
	w[14] = (uint32(prefix7[0]) << 16) | (uint32(prefix7[1]) << 8) | uint32(prefix7[2])
	w[15] = binary.BigEndian.Uint32(prefix7[3:7])

	for i := 16; i < 30; i++ {
		val := sha256ScheduleInit[i-16]
		if i-2 >= 14 {
			s1 := sigma1(w[i-2])
			if i == 16 {
				s1 ^= sha256Sigma1Adjustment
			}
			val += s1
		}
		if i-7 >= 14 {
			val += w[i-7]
		}
		if i-15 >= 14 {
			s0 := sigma0(w[i-15])
			if i == 29 {
				s0 ^= sha256Sigma0Adjustment
			}
			val += s0
		}
		w[i] = val
	}
	w[30] = sigma1(w[28]) + w[23] + sigma0(w[15]) + w[14] + sha256Adjustment - sha256RoundConstants[14]
	expandSchedule(&w, 31)
	working := sha256Rounds(sha256StateInit, &w, 14)

	var out [8]uint32
	for i := 0; i < 8; i++ {
		out[i] = sha256Initial[i] + working[i]
	}
	return out
}

func sha256DigestV2(data []byte) [32]byte {
	length := uint64(57 + len(data))
	padZero := int((55 - int(length)%64 + 64) % 64)
	padded := make([]byte, 0, len(data)-7+1+padZero+8)
	padded = append(padded, data[7:]...)
	padded = append(padded, 0x80)
	padded = append(padded, make([]byte, padZero)...)
	var lenBuf [8]byte
	binary.BigEndian.PutUint64(lenBuf[:], length*8)
	padded = append(padded, lenBuf[:]...)

	state := sha256InitV2(data[:7])
	var w [64]uint32
	for off := 0; off < len(padded); off += 64 {
		for i := 0; i < 16; i++ {
			w[i] = binary.BigEndian.Uint32(padded[off+i*4 : off+i*4+4])
		}
		expandSchedule(&w, 16)
		working := sha256Rounds(state, &w, 0)
		for i := 0; i < 8; i++ {
			state[i] += working[i]
		}
	}

	var digest [32]byte
	for i := 0; i < 8; i++ {
		binary.BigEndian.PutUint32(digest[i*4:i*4+4], state[i])
	}
	return digest
}

func wordsLE4Even(data []byte) []uint32 {
	rem := (4 - (len(data) % 4)) % 4
	padded := make([]byte, len(data)+rem)
	copy(padded, data)
	count := len(padded) / 4
	words := make([]uint32, count)
	for i := 0; i < count; i++ {
		words[i] = binary.LittleEndian.Uint32(padded[i*4 : i*4+4])
	}
	if len(words)%2 == 1 {
		words = append(words, 0)
	}
	return words
}

func cs64DigestV2(data []byte, digest [32]byte) (uint32, uint32) {
	keyA := binary.LittleEndian.Uint32(digest[0:4]) | 1
	keyB := binary.LittleEndian.Uint32(digest[4:8]) | 1
	factors := [2]uint32{keyA * cs64Factor, keyB * cs64Factor}

	terms := make([]uint32, 0, 32)
	offsets := make([]uint32, 0, 32)
	for i, pair := range cs64Coefficients {
		terms = append(terms, pair[0]*factors[i%2])
		offsets = append(offsets, pair[1])
	}

	prefixed := make([]byte, 1+len(data))
	copy(prefixed[1:], data)
	for i, word := range wordsLE4Even(prefixed) {
		var term, off uint32
		if i%2 == 0 {
			term = word * keyA
			off = rol16(word) * 0xEF0569FB
		} else {
			term = word * keyB
			off = rol16(word) * 0xC31713DB
		}
		if i == 0 {
			term += cs64Adjustment0 * factors[0]
			off += cs64Adjustment1
		}
		terms = append(terms, term)
		offsets = append(offsets, off)
	}

	var swapAcc, swapLast, state, acc uint32
	for i := 0; i+1 < len(terms); i += 2 {
		x, y := terms[i], terms[i+1]
		t := rol16(offsets[i] + x)
		q := t * 0x76F50F34
		swapAcc += rol16(q)*0xC3EFEA97 + q
		t = rol16(offsets[i+1] + y)
		q = t * 0x1881CE3C
		swapLast = rol16(q)*0x35BD1EC9 + q
		swapAcc += swapLast

		state = state*keyA + x
		state = rol16(state) * 0xCF98B111
		state = rol16(state) * 0x87085B9F
		state = rol16(state) * 0x12CEB96D
		state = rol16(state) * 0x257E1D83
		acc += state

		t = state*keyB + y
		t = rol16(t) * 0xA27416F5
		t = rol16(t) * 0xD38396FF
		state = rol16(rol16(t)*0x7C932B89) * 0xBFA49F69
		acc += state
	}
	return swapLast ^ state, swapAcc ^ acc
}

// generateSecMSGECv2 produces the v2 Sec-MS-GEC token "<16-hex>-<64-hex>".
func generateSecMSGECv2(unixSeconds float64) string {
	ticks := int64(unixSeconds) + 11644473600
	ticks -= ticks % 300
	ticks *= 10_000_000
	data := []byte(fmt.Sprintf("%d%s", ticks, edgeTrustedClientToken))

	digest := sha256DigestV2(data)
	w0, w1 := cs64DigestV2(data, digest)
	var csBuf [8]byte
	binary.LittleEndian.PutUint32(csBuf[0:4], w0)
	binary.LittleEndian.PutUint32(csBuf[4:8], w1)

	return strings.ToUpper(hex.EncodeToString(csBuf[:])) + "-" + strings.ToUpper(hex.EncodeToString(digest[:]))
}

func generateMUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return strings.ToUpper(hex.EncodeToString(b[:]))
}

func parseServerDateSeconds(headerVal string) (float64, bool) {
	if headerVal == "" {
		return 0, false
	}
	t, err := time.Parse(time.RFC1123, headerVal)
	if err != nil {
		t, err = time.Parse(time.RFC1123Z, headerVal)
		if err != nil {
			return 0, false
		}
	}
	return float64(t.UTC().Unix()), true
}
