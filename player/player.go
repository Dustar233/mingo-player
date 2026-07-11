package player

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gopxl/beep"
	"github.com/gopxl/beep/mp3"
	"github.com/gopxl/beep/speaker"
)

type playbackCommand int

const (
	commandNext playbackCommand = iota + 1
	commandPrevious
)

var supportedExtensions = map[string]struct{}{
	".mp3": {},
}

var StopPlayer = make(chan bool, 1)

var speakerInitOnce sync.Once
var speakerInitErr error

var stateMu sync.RWMutex
var ctrlNow *beep.Ctrl
var streamer beep.StreamSeekCloser
var formatNow beep.Format
var nowMusicName string
var musicLength time.Duration
var playlist []string
var currentIndex = -1

var commandCh = make(chan playbackCommand, 1)

func GetNowPos() time.Duration {
	stateMu.RLock()
	currentStreamer := streamer
	currentFormat := formatNow
	stateMu.RUnlock()
	if currentStreamer == nil {
		return 0
	}

	speaker.Lock()
	currentTime := currentFormat.SampleRate.D(currentStreamer.Position())
	speaker.Unlock()
	return currentTime
}

func CurrentLength() time.Duration {
	stateMu.RLock()
	defer stateMu.RUnlock()
	return musicLength
}

func IsPaused() bool {
	stateMu.RLock()
	currentCtrl := ctrlNow
	stateMu.RUnlock()
	if currentCtrl == nil {
		return false
	}

	speaker.Lock()
	paused := currentCtrl.Paused
	speaker.Unlock()
	return paused
}

func CurrentTrack() string {
	stateMu.RLock()
	defer stateMu.RUnlock()
	return filepath.Base(nowMusicName)
}

func SwitchPause() {
	stateMu.RLock()
	currentCtrl := ctrlNow
	stateMu.RUnlock()
	if currentCtrl == nil {
		return
	}

	speaker.Lock()
	currentCtrl.Paused = !currentCtrl.Paused
	speaker.Unlock()
}

func Previous() {
	sendCommand(commandPrevious)
}

func Next() {
	sendCommand(commandNext)
}

func Stop() {
	select {
	case StopPlayer <- true:
	default:
	}
}

func ResolveStartTrack(name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return findTrackInCurrentDirectory()
	}

	absoluteName, err := filepath.Abs(name)
	if err != nil {
		return "", fmt.Errorf("resolve track path: %w", err)
	}

	info, err := os.Stat(absoluteName)
	if err != nil {
		return "", fmt.Errorf("stat track: %w", err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("track path is a directory: %s", absoluteName)
	}
	if !isSupportedTrack(absoluteName) {
		return "", fmt.Errorf("unsupported track type %s", filepath.Ext(absoluteName))
	}

	return absoluteName, nil
}

func Play(name string) {
	tracks, selectedIndex, err := scanTracks(name)
	if err != nil {
		panic(err)
	}

	drainSignals()
	stateMu.Lock()
	playlist = tracks
	currentIndex = selectedIndex
	stateMu.Unlock()

	for {
		finished, err := startTrack()
		if err != nil {
			panic(err)
		}

		select {
		case <-StopPlayer:
			stopCurrentPlayback()
			return
		case command := <-commandCh:
			stopCurrentPlayback()
			shiftTrack(command)
		case <-finished:
			stopCurrentPlayback()
			shiftTrack(commandNext)
		}
	}
}

func scanTracks(name string) ([]string, int, error) {
	absoluteName, err := ResolveStartTrack(name)
	if err != nil {
		return nil, -1, err
	}

	directory := filepath.Dir(absoluteName)
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, -1, fmt.Errorf("read music directory: %w", err)
	}

	var tracks []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !isSupportedTrack(entry.Name()) {
			continue
		}
		tracks = append(tracks, filepath.Join(directory, entry.Name()))
	}

	if len(tracks) == 0 {
		return nil, -1, fmt.Errorf("no mp3 files found in %s", directory)
	}

	sort.Strings(tracks)

	for index, track := range tracks {
		if samePath(track, absoluteName) {
			return tracks, index, nil
		}
	}

	return nil, -1, fmt.Errorf("track %s not found in playlist", absoluteName)
}

func samePath(left string, right string) bool {
	return strings.EqualFold(filepath.Clean(left), filepath.Clean(right))
}

func isSupportedTrack(name string) bool {
	_, ok := supportedExtensions[strings.ToLower(filepath.Ext(name))]
	return ok
}

func findTrackInCurrentDirectory() (string, error) {
	workingDir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get current directory: %w", err)
	}

	entries, err := os.ReadDir(workingDir)
	if err != nil {
		return "", fmt.Errorf("read current directory: %w", err)
	}

	var tracks []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !isSupportedTrack(entry.Name()) {
			continue
		}
		tracks = append(tracks, filepath.Join(workingDir, entry.Name()))
	}

	if len(tracks) == 0 {
		return "", fmt.Errorf("no supported audio files found in %s", workingDir)
	}

	sort.Strings(tracks)
	return tracks[0], nil
}

func startTrack() (chan struct{}, error) {
	stateMu.RLock()
	name := playlist[currentIndex]
	stateMu.RUnlock()

	file, err := os.Open(name)
	if err != nil {
		return nil, fmt.Errorf("open track: %w", err)
	}

	decodedStreamer, decodedFormat, err := mp3.Decode(file)
	if err != nil {
		closeErr := file.Close()
		if closeErr != nil {
			return nil, fmt.Errorf("close track after decode failure: %w", closeErr)
		}
		return nil, fmt.Errorf("decode mp3: %w", err)
	}

	speakerInitOnce.Do(func() {
		speakerInitErr = speaker.Init(decodedFormat.SampleRate, decodedFormat.SampleRate.N(time.Second/10))
	})
	if speakerInitErr != nil {
		closeErr := decodedStreamer.Close()
		if closeErr != nil {
			return nil, fmt.Errorf("close track after speaker init failure: %w", closeErr)
		}
		return nil, speakerInitErr
	}

	finished := make(chan struct{}, 1)
	currentCtrl := &beep.Ctrl{Streamer: decodedStreamer}

	stateMu.Lock()
	streamer = decodedStreamer
	formatNow = decodedFormat
	ctrlNow = currentCtrl
	nowMusicName = name
	musicLength = decodedFormat.SampleRate.D(decodedStreamer.Len())
	stateMu.Unlock()

	speaker.Play(beep.Seq(currentCtrl, beep.Callback(func() {
		finished <- struct{}{}
	})))

	return finished, nil
}

func stopCurrentPlayback() {
	speaker.Clear()

	stateMu.Lock()
	currentStreamer := streamer
	streamer = nil
	ctrlNow = nil
	musicLength = 0
	stateMu.Unlock()

	if currentStreamer != nil {
		_ = currentStreamer.Close()
	}
}

func shiftTrack(command playbackCommand) {
	stateMu.Lock()
	defer stateMu.Unlock()
	if len(playlist) == 0 {
		return
	}

	switch command {
	case commandPrevious:
		currentIndex = (currentIndex - 1 + len(playlist)) % len(playlist)
	default:
		currentIndex = (currentIndex + 1) % len(playlist)
	}
}

func sendCommand(command playbackCommand) {
	select {
	case commandCh <- command:
	default:
		select {
		case <-commandCh:
		default:
		}
		commandCh <- command
	}
}

func drainSignals() {
	for {
		select {
		case <-StopPlayer:
		case <-commandCh:
		default:
			return
		}
	}
}
