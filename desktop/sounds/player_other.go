//go:build !windows

package sounds

import "errors"

type Player struct{}
func (Player) Play(string) error { return errors.New("native reminder sound playback is supported on Windows only") }
func (Player) PlayDefault() error { return errors.New("native reminder sound playback is supported on Windows only") }
func (Player) Stop() {}
