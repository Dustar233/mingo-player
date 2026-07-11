package player

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// This should stop in 5s
func TestPlay(t *testing.T) {
	if _, err := os.Stat("D:\\Project_Files\\musicPlayer\\test.mp3"); err != nil {
		t.Skip("sample mp3 fixture not present")
	}
	go Play("D:\\Project_Files\\musicPlayer\\test.mp3")
	time.Sleep(5 * time.Second)
	Stop()

}

func TestSwitchPause(t *testing.T) {
	if _, err := os.Stat("D:\\Project_Files\\musicPlayer\\test.mp3"); err != nil {
		t.Skip("sample mp3 fixture not present")
	}
	go Play("D:\\Project_Files\\musicPlayer\\test.mp3")
	time.Sleep(4 * time.Second)
	SwitchPause()
	time.Sleep(4 * time.Second)
	SwitchPause()
	time.Sleep(4 * time.Second)
	Stop()
}

func TestScanTracks(t *testing.T) {
	tempDir := t.TempDir()
	files := []string{
		"b-song.mp3",
		"a-song.mp3",
		"notes.txt",
	}

	for _, name := range files {
		path := filepath.Join(tempDir, name)
		if err := os.WriteFile(path, []byte("x"), 0644); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}

	selectedTrack := filepath.Join(tempDir, "b-song.mp3")
	tracks, index, err := scanTracks(selectedTrack)
	if err != nil {
		t.Fatalf("scan tracks: %v", err)
	}

	expected := []string{
		filepath.Join(tempDir, "a-song.mp3"),
		filepath.Join(tempDir, "b-song.mp3"),
	}
	if !reflect.DeepEqual(tracks, expected) {
		t.Fatalf("tracks mismatch: got %v want %v", tracks, expected)
	}
	if index != 1 {
		t.Fatalf("selected index mismatch: got %d want %d", index, 1)
	}
}

func TestResolveStartTrackWithArgument(t *testing.T) {
	tempDir := t.TempDir()
	selectedTrack := filepath.Join(tempDir, "b-song.mp3")
	if err := os.WriteFile(selectedTrack, []byte("x"), 0644); err != nil {
		t.Fatalf("create selected track: %v", err)
	}

	resolved, err := ResolveStartTrack(selectedTrack)
	if err != nil {
		t.Fatalf("resolve track: %v", err)
	}
	if resolved != selectedTrack {
		t.Fatalf("resolved track mismatch: got %s want %s", resolved, selectedTrack)
	}
}

func TestResolveStartTrackWithoutArgument(t *testing.T) {
	tempDir := t.TempDir()
	originalDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	defer func() {
		_ = os.Chdir(originalDir)
	}()

	files := []string{
		"b-song.mp3",
		"a-song.mp3",
		"cover.png",
	}
	for _, name := range files {
		path := filepath.Join(tempDir, name)
		if err := os.WriteFile(path, []byte("x"), 0644); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}

	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("change directory: %v", err)
	}

	resolved, err := ResolveStartTrack("")
	if err != nil {
		t.Fatalf("resolve default track: %v", err)
	}

	expected := filepath.Join(tempDir, "a-song.mp3")
	if resolved != expected {
		t.Fatalf("default track mismatch: got %s want %s", resolved, expected)
	}
}
