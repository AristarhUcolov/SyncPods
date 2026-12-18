//go:build windows

package win

import (
	"time"

	"golang.org/x/sys/windows"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

var (
	user32         = windows.NewLazySystemDLL("user32.dll")
	procKeybdEvent = user32.NewProc("keybd_event")
)

const (
	vkMediaNext      = 0xB0
	vkMediaPrev      = 0xB1
	vkMediaPlayPause = 0xB3
	keyExtended      = 0x0001
	keyUp            = 0x0002
)

func pressKey(vk uintptr) {
	procKeybdEvent.Call(vk, 0, keyExtended, 0)
	procKeybdEvent.Call(vk, 0, keyExtended|keyUp, 0)
}

// mediaControl drives the active player with media keys. Windows routes
// them to the current media session (browser, Spotify, Media Player, ...).
// Whether something is playing is read from the output peak meter.
type mediaControl struct {
	audio *audioService
}

func (m *mediaControl) PauseIfPlaying() (bool, any, error) {
	playing, err := m.audio.isPlaying()
	if err != nil || !playing {
		return false, nil, err
	}
	pressKey(vkMediaPlayPause)
	return true, true, nil
}

func (m *mediaControl) Resume(token any) error {
	// Give the AirPods' audio route a moment to come back.
	time.Sleep(300 * time.Millisecond)
	if playing, err := m.audio.isPlaying(); err == nil && playing {
		return nil // already resumed by the user
	}
	pressKey(vkMediaPlayPause)
	return nil
}

func (m *mediaControl) Command(c platform.MediaCommand) error {
	switch c {
	case platform.MediaNext:
		pressKey(vkMediaNext)
	case platform.MediaPrevious:
		pressKey(vkMediaPrev)
	case platform.MediaPlay, platform.MediaPause:
		playing, err := m.audio.isPlaying()
		if err == nil && playing == (c == platform.MediaPlay) {
			return nil
		}
		pressKey(vkMediaPlayPause)
	default:
		pressKey(vkMediaPlayPause)
	}
	return nil
}
