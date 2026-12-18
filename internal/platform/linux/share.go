//go:build linux

package linux

import (
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"

	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

// shareSink is the combined output SyncPods creates to share audio.
const shareSink = "syncpods_share"

// sharer plays the system audio on two outputs at once (for example the
// AirPods and a friend's headphones) with the combine-sink module of
// PulseAudio, which PipeWire's pulse server implements too.
type sharer struct {
	log   *slog.Logger
	pactl string

	mu     sync.Mutex
	module string   // index of the loaded module, "" when not sharing
	slaves []string // outputs playing together
	prev   string   // default output before sharing
}

func (s *sharer) outputs() ([]platform.AudioOutput, error) {
	if s.pactl == "" {
		return nil, platform.ErrNotSupported
	}
	out, err := runTool(s.pactl, "list", "sinks")
	if err != nil {
		return nil, err
	}
	var outs []platform.AudioOutput
	for _, k := range parsePactlSinks(out) {
		if k.Name == shareSink {
			continue
		}
		outs = append(outs, platform.AudioOutput{ID: k.Name, Name: k.Description, Bluetooth: k.Bluetooth, Address: k.Address})
	}
	return outs, nil
}

func (s *sharer) active() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.module == "" {
		return nil
	}
	// The user may have removed the module, or the sound server restarted.
	if out, err := runTool(s.pactl, "list", "short", "modules"); err == nil && !slices.Contains(pactlColumn(out), s.module) {
		s.module, s.slaves = "", nil
		return nil
	}
	return slices.Clone(s.slaves)
}

func (s *sharer) start(ids []string) error {
	if s.pactl == "" {
		return platform.ErrNotSupported
	}
	if len(ids) < 2 {
		return errors.New("choose two outputs")
	}
	for _, id := range ids {
		if id == "" || strings.ContainsAny(id, " ,=\"'") {
			return errors.New("invalid output name")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.module != "" {
		s.stopLocked()
	}
	prev := ""
	if out, err := runTool(s.pactl, "get-default-sink"); err == nil {
		prev = strings.TrimSpace(out)
	} else if out, err := runTool(s.pactl, "info"); err == nil {
		prev = pactlDefaultSink(out)
	}
	idx, err := runTool(s.pactl, "load-module", "module-combine-sink", "sink_name="+shareSink,
		"slaves="+strings.Join(ids, ","), "sink_properties=device.description=SyncPods")
	if err != nil {
		return err
	}
	s.module, s.slaves, s.prev = strings.TrimSpace(idx), slices.Clone(ids), prev
	if _, err := runTool(s.pactl, "set-default-sink", shareSink); err != nil {
		s.stopLocked()
		return err
	}
	// Move what is playing now; new streams follow the default output.
	if out, err := runTool(s.pactl, "list", "short", "sink-inputs"); err == nil {
		for _, id := range pactlColumn(out) {
			if _, err := runTool(s.pactl, "move-sink-input", id, shareSink); err != nil {
				s.log.Debug("moving stream failed", "stream", id, "err", err)
			}
		}
	}
	s.log.Info("sharing audio", "outputs", strings.Join(ids, ","))
	return nil
}

func (s *sharer) stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.module == "" {
		return nil
	}
	return s.stopLocked()
}

// stopLocked restores the previous default output, then removes the
// combined output (the sound server moves its streams to the default).
func (s *sharer) stopLocked() error {
	back := s.prev
	if (back == "" || back == shareSink) && len(s.slaves) > 0 {
		back = s.slaves[0]
	}
	if back != "" && back != shareSink {
		if _, err := runTool(s.pactl, "set-default-sink", back); err != nil {
			s.log.Warn("restoring the default output failed", "err", err)
		}
	}
	_, err := runTool(s.pactl, "unload-module", s.module)
	s.module, s.slaves, s.prev = "", nil, ""
	s.log.Info("stopped sharing audio")
	return err
}
