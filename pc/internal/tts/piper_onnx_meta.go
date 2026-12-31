package tts

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

type piperConfigJSON struct {
	Audio struct {
		SampleRate int `json:"sample_rate"`
	} `json:"audio"`
	Espeak struct {
		Voice string `json:"voice"`
	} `json:"espeak"`
	NumSpeakers  int              `json:"num_speakers"`
	PhonemeIDMap map[string][]int `json:"phoneme_id_map"`
}

// GenerateTokensFromPiperJSON converts a standard Piper .onnx.json into sherpa-onnx tokens.txt
// and returns model metadata needed by sherpa-onnx.
func GenerateTokensFromPiperJSON(jsonPath, tokensPath string) (sampleRate int, espeakVoice string, nSpeakers int, err error) {
	raw, err := os.ReadFile(jsonPath)
	if err != nil {
		return 0, "", 0, err
	}
	var cfg piperConfigJSON
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return 0, "", 0, fmt.Errorf("parse piper json: %w", err)
	}
	if len(cfg.PhonemeIDMap) == 0 {
		return 0, "", 0, fmt.Errorf("phoneme_id_map rỗng trong %s", jsonPath)
	}

	type tokenEntry struct {
		sym string
		id  int
	}
	entries := make([]tokenEntry, 0, len(cfg.PhonemeIDMap))
	for sym, ids := range cfg.PhonemeIDMap {
		if len(ids) == 0 {
			continue
		}
		entries = append(entries, tokenEntry{sym: sym, id: ids[0]})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].id < entries[j].id
	})

	var sb strings.Builder
	for _, e := range entries {
		sb.WriteString(e.sym)
		sb.WriteByte(' ')
		sb.WriteString(strconv.Itoa(e.id))
		sb.WriteByte('\n')
	}
	if err := os.WriteFile(tokensPath, []byte(sb.String()), 0o644); err != nil {
		return 0, "", 0, err
	}

	sr := cfg.Audio.SampleRate
	if sr <= 0 {
		sr = 22050
	}
	voice := cfg.Espeak.Voice
	if voice == "" {
		voice = "vi"
	}
	speakers := cfg.NumSpeakers
	if speakers <= 0 {
		speakers = 1
	}
	return sr, voice, speakers, nil
}

// EnsurePiperONNXMetadata appends sherpa-onnx required metadata_props (field 14 of ONNX ModelProto)
// to a raw Piper .onnx file if it does not already contain "model_type".
// Protobuf wire format permits appending repeated message fields directly to the end of a serialized message.
func EnsurePiperONNXMetadata(onnxPath string, sampleRate int, espeakVoice string, nSpeakers int) error {
	data, err := os.ReadFile(onnxPath)
	if err != nil {
		return err
	}
	// If already patched for sherpa-onnx, skip
	if bytes.Contains(data, []byte("model_type")) && bytes.Contains(data, []byte("has_espeak")) {
		return nil
	}

	props := []struct{ k, v string }{
		{"model_type", "vits"},
		{"comment", "piper"},
		{"language", "Vietnamese"},
		{"voice", espeakVoice},
		{"has_espeak", "1"},
		{"n_speakers", strconv.Itoa(nSpeakers)},
		{"sample_rate", strconv.Itoa(sampleRate)},
		{"add_blank", "1"},
		{"jieba", "0"},
	}

	var extra bytes.Buffer
	for _, p := range props {
		entry := encodeStringStringEntry(p.k, p.v)
		// Field 14, wire type 2 (length-delimited): tag = (14 << 3) | 2 = 114 (0x72)
		extra.WriteByte((14 << 3) | 2)
		writeVarint(&extra, uint64(len(entry)))
		extra.Write(entry)
	}

	f, err := os.OpenFile(onnxPath, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	_, werr := f.Write(extra.Bytes())
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

func encodeStringStringEntry(k, v string) []byte {
	var buf bytes.Buffer
	// field 1 (key): tag = (1 << 3) | 2 = 0x0a
	buf.WriteByte(0x0a)
	writeVarint(&buf, uint64(len(k)))
	buf.WriteString(k)
	// field 2 (value): tag = (2 << 3) | 2 = 0x12
	buf.WriteByte(0x12)
	writeVarint(&buf, uint64(len(v)))
	buf.WriteString(v)
	return buf.Bytes()
}

func writeVarint(buf *bytes.Buffer, v uint64) {
	var tmp [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(tmp[:], v)
	buf.Write(tmp[:n])
}
