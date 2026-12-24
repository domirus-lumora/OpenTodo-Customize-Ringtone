package sounds

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func pcmWAV(seconds int) []byte {
	const rate, channels, bits = 8000, 1, 16
	dataSize := rate * channels * (bits/8) * seconds
	b := make([]byte, 44+dataSize)
	copy(b[0:4], "RIFF")
	binary.LittleEndian.PutUint32(b[4:8], uint32(len(b)-8))
	copy(b[8:12], "WAVE")
	copy(b[12:16], "fmt ")
	binary.LittleEndian.PutUint32(b[16:20], 16)
	binary.LittleEndian.PutUint16(b[20:22], 1)
	binary.LittleEndian.PutUint16(b[22:24], channels)
	binary.LittleEndian.PutUint32(b[24:28], rate)
	binary.LittleEndian.PutUint32(b[28:32], rate*channels*(bits/8))
	binary.LittleEndian.PutUint16(b[32:34], channels*(bits/8))
	binary.LittleEndian.PutUint16(b[34:36], bits)
	copy(b[36:40], "data")
	binary.LittleEndian.PutUint32(b[40:44], uint32(dataSize))
	return b
}

func TestValidateWAV(t *testing.T) {
	if err := ValidateWAV(pcmWAV(2)); err != nil { t.Fatal(err) }
	if err := ValidateWAV(pcmWAV(31)); err == nil { t.Fatal("expected duration limit") }
	if err := ValidateWAV([]byte("not audio")); err == nil { t.Fatal("expected invalid WAV rejection") }
}

func TestValidateWAVRejectsInconsistentContainerAndPCMHeaders(t *testing.T) {
	valid := pcmWAV(1)

	badLength := append([]byte(nil), valid...)
	binary.LittleEndian.PutUint32(badLength[4:8], uint32(len(badLength)))
	if err := ValidateWAV(badLength); err == nil {
		t.Fatal("expected oversized RIFF length to be rejected")
	}

	badAlignment := append([]byte(nil), valid...)
	binary.LittleEndian.PutUint16(badAlignment[32:34], 1)
	if err := ValidateWAV(badAlignment); err == nil {
		t.Fatal("expected inconsistent PCM block alignment to be rejected")
	}

	badRate := append([]byte(nil), valid...)
	binary.LittleEndian.PutUint32(badRate[28:32], 1)
	if err := ValidateWAV(badRate); err == nil {
		t.Fatal("expected inconsistent PCM byte rate to be rejected")
	}
}

func TestValidateWAVRejectsIncompletePCMFrames(t *testing.T) {
	b := pcmWAV(1)
	binary.LittleEndian.PutUint32(b[4:8], uint32(len(b)-9))
	binary.LittleEndian.PutUint32(b[40:44], uint32(len(b)-45))
	if err := ValidateWAV(b); err == nil {
		t.Fatal("expected partial PCM sample frame to be rejected")
	}
}

func TestImportAndPersistPreference(t *testing.T) {
	root := t.TempDir()
	store, err := Open(root)
	if err != nil { t.Fatal(err) }
	source := filepath.Join(root, "bell.wav")
	if err := os.WriteFile(source, pcmWAV(1), 0o600); err != nil { t.Fatal(err) }
	id, err := store.Import(source)
	if err != nil { t.Fatal(err) }
	if _, err := store.Path(id); err != nil { t.Fatal(err) }
	if err := store.SetPreference(Preference{Mode:Custom, SoundID:id}); err != nil { t.Fatal(err) }
	p, err := store.Preference()
	if err != nil { t.Fatal(err) }
	if p.Mode != Custom || p.SoundID != id { t.Fatalf("unexpected preference: %#v", p) }
}
