//go:build !windows

package tts

import (
	"context"
	"errors"
)

type piperNativeEngine struct{}

func newPiperNativeEngine() *piperNativeEngine { return &piperNativeEngine{} }

func (e *piperNativeEngine) SynthesizeWAV(_ context.Context, _, _, _, _, _, _, _ string, _ int32, _ float32) ([]byte, error) {
	return nil, errors.New("Piper native C-API currently supports Windows x64")
}

func (e *piperNativeEngine) ReleaseIfVoice(_ string) {}
func (e *piperNativeEngine) Release()                {}
