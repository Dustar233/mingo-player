package main

import (
	"fmt"
	"musicPlayer/player"
	"musicPlayer/terminalUI"
	"os"
)

func main() {
	var trackArg string
	args := os.Args[1:]
	if len(args) > 1 {
		_, _ = fmt.Fprintln(os.Stderr, "usage: musicPlayer [audio-file]")
		os.Exit(1)
	}
	if len(args) == 1 {
		trackArg = args[0]
	}

	startTrack, err := player.ResolveStartTrack(trackArg)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	go player.Play(startTrack)
	if err := terminalUI.Run(); err != nil {
		player.Stop()
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
