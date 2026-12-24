//go:build windows

package sounds

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	sndAsync = 0x0001
	sndNodefault = 0x0002
	sndFilename = 0x00020000
	sndAlias = 0x00010000
)

var playSoundW = windows.NewLazySystemDLL("winmm.dll").NewProc("PlaySoundW")

// Player uses the Windows multimedia API for bounded PCM WAV files. Playback
// is asynchronous so a reminder never blocks the scheduler goroutine.
type Player struct{}

func (Player) Play(path string) error {
	if err := playSoundW.Find(); err != nil { return fmt.Errorf("load Windows audio API: %w", err) }
	p, err := windows.UTF16PtrFromString(path)
	if err != nil { return err }
	r, _, callErr := playSoundW.Call(uintptr(unsafe.Pointer(p)), 0, sndFilename|sndAsync|sndNodefault)
	if r == 0 { if callErr != nil && callErr != windows.ERROR_SUCCESS { return fmt.Errorf("Windows could not play reminder WAV: %w", callErr) }; return errors.New("Windows could not play reminder WAV") }
	return nil
}

func (Player) PlayDefault() error {
	if err := playSoundW.Find(); err != nil { return fmt.Errorf("load Windows audio API: %w", err) }
	name, _ := windows.UTF16PtrFromString("SystemAsterisk")
	r, _, callErr := playSoundW.Call(uintptr(unsafe.Pointer(name)), 0, sndAlias|sndAsync|sndNodefault)
	if r == 0 { if callErr != nil && callErr != windows.ERROR_SUCCESS { return fmt.Errorf("play Windows default reminder sound: %w", callErr) }; return errors.New("Windows default reminder sound could not be played") }
	return nil
}

func (Player) Stop() {
	_, _, _ = playSoundW.Call(0, 0, 0)
}
