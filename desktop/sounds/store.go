// Package sounds stores user-selected reminder sounds in the desktop data
// directory. The first Windows increment deliberately accepts bounded PCM WAV
// files only; it does not execute, stream, or fetch user-provided content.
package sounds

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	MaxFileBytes = 10 << 20
	MaxDurationSeconds = 30
)

type Mode string
const (
	SystemDefault Mode = "system"
	Muted Mode = "muted"
	Custom Mode = "custom"
)

type Preference struct {
	Mode Mode `json:"mode"`
	SoundID string `json:"soundId,omitempty"`
}

type Store struct {
	dir string
}

func Open(dataDir string) (*Store, error) {
	dir := filepath.Join(dataDir, "sounds")
	if err := os.MkdirAll(dir, 0o700); err != nil { return nil, fmt.Errorf("create sound directory: %w", err) }
	return &Store{dir: dir}, nil
}

// Import validates and copies a WAV into managed storage. The returned ID is a
// content hash, so importing the same sound twice does not create duplicates.
func (s *Store) Import(source string) (string, error) {
	f, err := os.Open(source)
	if err != nil { return "", fmt.Errorf("open sound file: %w", err) }
	defer f.Close()
	info, err := f.Stat()
	if err != nil { return "", err }
	if !info.Mode().IsRegular() { return "", errors.New("sound source must be a regular file") }
	if info.Size() <= 0 || info.Size() > MaxFileBytes { return "", fmt.Errorf("WAV file must be between 1 byte and %d bytes", MaxFileBytes) }
	raw, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil { return "", fmt.Errorf("read sound file: %w", err) }
	if len(raw) > MaxFileBytes { return "", fmt.Errorf("WAV file exceeds %d bytes", MaxFileBytes) }
	if err := ValidateWAV(raw); err != nil { return "", err }
	sum := sha256.Sum256(raw)
	id := hex.EncodeToString(sum[:])
	dest := filepath.Join(s.dir, id+".wav")
	if _, err := os.Stat(dest); err == nil { return id, nil }
	tmp, err := os.CreateTemp(s.dir, ".sound-*.tmp")
	if err != nil { return "", err }
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil { tmp.Close(); return "", err }
	if _, err := tmp.Write(raw); err != nil { tmp.Close(); return "", err }
	if err := tmp.Sync(); err != nil { tmp.Close(); return "", err }
	if err := tmp.Close(); err != nil { return "", err }
	if err := os.Rename(tmpName, dest); err != nil {
		if _, statErr := os.Stat(dest); statErr == nil { return id, nil }
		return "", fmt.Errorf("save sound file: %w", err)
	}
	return id, nil
}

// ValidateWAV accepts ordinary PCM WAV only. Bounds prevent malformed headers
// and unexpectedly long files from reaching the native audio API.
func ValidateWAV(b []byte) error {
	if len(b) < 44 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return errors.New("unsupported sound: choose a PCM WAV file")
	}
	riffEnd := uint64(le32(b[4:8])) + 8
	if riffEnd < 44 || riffEnd > uint64(len(b)) {
		return errors.New("invalid WAV container length")
	}
	var format uint16
	var channels uint16
	var sampleRate uint32
	var byteRate uint32
	var blockAlign uint16
	var bits uint16
	var dataBytes uint32
	foundFmt, foundData := false, false
	for off := uint64(12); off+8 <= riffEnd; {
		tag := string(b[off:off+4])
		n := uint64(le32(b[off+4:off+8]))
		start := off+8
		end := start+n
		if end > riffEnd { return errors.New("invalid WAV chunk length") }
		switch tag {
		case "fmt ":
			if n < 16 { return errors.New("invalid WAV format chunk") }
			format = le16(b[int(start):int(start+2)])
			channels = le16(b[int(start+2):int(start+4)])
			sampleRate = le32(b[int(start+4):int(start+8)])
			byteRate = le32(b[int(start+8):int(start+12)])
			blockAlign = le16(b[int(start+12):int(start+14)])
			bits = le16(b[int(start+14):int(start+16)])
			foundFmt = true
		case "data":
			dataBytes = uint32(n)
			foundData = true
		}
		next := end + (n & 1)
		if next > riffEnd { return errors.New("invalid WAV chunk padding") }
		off = next
	}
	if !foundFmt || !foundData || dataBytes == 0 { return errors.New("WAV file is missing its format or audio data") }
	if format != 1 || (channels != 1 && channels != 2) || sampleRate < 8000 || sampleRate > 192000 || (bits != 8 && bits != 16) {
		return errors.New("WAV must be uncompressed PCM, mono or stereo, 8/16-bit, 8–192 kHz")
	}
	bytesPerSample := uint64(channels) * uint64(bits/8)
	bytesPerSecond := uint64(sampleRate) * bytesPerSample
	if bytesPerSecond == 0 || uint64(byteRate) != bytesPerSecond || uint64(blockAlign) != bytesPerSample {
		return errors.New("WAV format header has inconsistent sample rates or alignment")
	}
	if uint64(dataBytes)%uint64(blockAlign) != 0 {
		return errors.New("WAV audio data does not contain complete PCM sample frames")
	}
	if uint64(dataBytes) > bytesPerSecond*MaxDurationSeconds {
		return fmt.Errorf("WAV duration must not exceed %d seconds", MaxDurationSeconds)
	}
	return nil
}

func le16(b []byte) uint16 { return uint16(b[0]) | uint16(b[1])<<8 }
func le32(b []byte) uint32 { return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24 }

func (s *Store) SetPreference(p Preference) error {
	switch p.Mode {
	case SystemDefault, Muted:
		p.SoundID = ""
	case Custom:
		if len(p.SoundID) != 64 || strings.Trim(p.SoundID, "0123456789abcdef") != "" {
			return errors.New("custom sound ID is invalid")
		}
		if _, err := os.Stat(filepath.Join(s.dir, p.SoundID+".wav")); err != nil {
			return errors.New("selected custom sound does not exist")
		}
	default:
		return errors.New("unknown reminder sound mode")
	}
	data, err := json.Marshal(p)
	if err != nil { return err }
	tmp, err := os.CreateTemp(s.dir, ".preference-*.tmp")
	if err != nil { return err }
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o600); err != nil { tmp.Close(); return err }
	if _, err := tmp.Write(data); err != nil { tmp.Close(); return err }
	if err := tmp.Sync(); err != nil { tmp.Close(); return err }
	if err := tmp.Close(); err != nil { return err }
	return os.Rename(name, filepath.Join(s.dir, "preference.json"))
}

func (s *Store) Preference() (Preference, error) {
	data, err := os.ReadFile(filepath.Join(s.dir, "preference.json"))
	if errors.Is(err, os.ErrNotExist) { return Preference{Mode:SystemDefault}, nil }
	if err != nil { return Preference{}, err }
	var p Preference
	if err := json.Unmarshal(data, &p); err != nil { return Preference{}, fmt.Errorf("read sound preference: %w", err) }
	if p.Mode == Custom {
		if len(p.SoundID) != 64 || strings.Trim(p.SoundID, "0123456789abcdef") != "" { return Preference{Mode:SystemDefault}, nil }
		if _, err := os.Stat(filepath.Join(s.dir, p.SoundID+".wav")); err != nil { return Preference{Mode:SystemDefault}, nil }
	} else if p.Mode != SystemDefault && p.Mode != Muted {
		return Preference{Mode:SystemDefault}, nil
	}
	return p, nil
}

func (s *Store) Path(id string) (string, error) {
	if len(id) != 64 || strings.Trim(id, "0123456789abcdef") != "" { return "", errors.New("invalid sound ID") }
	path := filepath.Join(s.dir, id+".wav")
	if _, err := os.Stat(path); err != nil { return "", err }
	return path, nil
}
