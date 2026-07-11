package terminalUI

import (
	"fmt"
	"musicPlayer/player"
	"os"
	"strings"
	"time"

	"golang.org/x/term"
)

var UIStop chan bool = make(chan bool, 1)
var terminalWidthEquals string
var terminalWidthUnderline string
var nowPos time.Duration = 0

func RegisterKeys() {

	// quit
	Register('q', func() {
		UIStop <- true
		player.Stop()
	})
	// pause
	Register('w', func() {
		player.SwitchPause()
	})
	// previous
	Register('a', func() {
		player.Previous()
	})
	// next
	Register('d', func() {
		player.Next()
	})
}

func init() {
	RegisterKeys()
	fd := int(os.Stdin.Fd())
	Width, _, err := term.GetSize(fd)
	if err != nil {
		Width = 80
	}

	terminalWidthEquals = strings.Repeat("=", Width)
	terminalWidthUnderline = strings.Repeat("=", Width)

}

func Run() (err error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return fmt.Errorf("terminal UI requires an interactive terminal on stdin")
	}

	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return fmt.Errorf("enable raw terminal mode: %w", err)
	}

	defer func() {
		restoreErr := term.Restore(fd, oldState)
		if err == nil && restoreErr != nil {
			err = fmt.Errorf("restore terminal mode: %w", restoreErr)
		}
	}()

	defer func() {
		_, _ = os.Stdout.WriteString("\x1b[?25h")
	}()

	_, _ = os.Stdout.WriteString("\x1b[?25l")

	keyCh := make(chan byte, 1)
	errCh := make(chan error, 1)
	go func() {
		buf := make([]byte, 1)
		for {
			_, readErr := os.Stdin.Read(buf)
			if readErr != nil {
				errCh <- readErr
				return
			}
			keyCh <- buf[0]
		}
	}()

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	drawUI()

	for {
		select {
		case <-UIStop:
			return nil
		case readErr := <-errCh:
			return fmt.Errorf("read terminal input: %w", readErr)
		case key := <-keyCh:
			Check(key)
			drawUI()
		case <-ticker.C:
			drawUI()
		}
	}
}

func drawUI() {
	nowPos = player.GetNowPos()
	var nowPercent float64
	currentLength := player.CurrentLength()
	if currentLength != 0 {
		nowPercent = nowPos.Seconds() / currentLength.Seconds()
	}
	if nowPercent < 0 {
		nowPercent = 0
	}
	if nowPercent > 1 {
		nowPercent = 1
	}

	progressBarWidth := len(terminalWidthEquals)
	filledWidth := int(nowPercent * float64(progressBarWidth))
	progressBar := strings.Repeat("■", filledWidth) + strings.Repeat("□", progressBarWidth-filledWidth)

	f := func() int {
		if len(terminalWidthEquals)/2-12 > 0 {
			return len(terminalWidthEquals)/2 - 12
		} else {
			return 0
		}
	}

	lines := []string{
		terminalWidthEquals,
		strings.Repeat(" ", f()) + "Mingo Player",
		terminalWidthEquals,
		fmt.Sprintf("Time: %s", time.Now().Format("2006-01-02 15:04:05")),
		fmt.Sprintf("Now playing:  %s", player.CurrentTrack()),
		"",
		"",
		"",
		progressBar,
		terminalWidthUnderline,
		"  q - quit | w - pause/resume | a - previous | d - next",
	}

	var ui strings.Builder
	for _, line := range lines {
		ui.WriteString(line)
		ui.WriteByte('\n')
	}

	_, _ = os.Stdout.WriteString("\x1b[H\x1b[J")
	_, _ = os.Stdout.WriteString(ui.String())
}
