package player

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/mp3"
)

// AudioPlayer wraps mygo/audio.Player with safe track switching, speed, volume, and seek.
type AudioPlayer struct {
	mu            sync.Mutex
	path          string
	p             *audio.Player
	volume        float64
	speed         float64
	duration      time.Duration
	seekGen       uint64
	needsPrerol   bool
	prerollActive bool
	prerollTarget time.Duration
	lastErr       string
}

func New() *AudioPlayer {
	return &AudioPlayer{
		volume: 0.9,
		speed:  1.0,
	}
}

func (a *AudioPlayer) Load(filePath string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.path == filePath && a.p != nil {
		return nil
	}
	a.closeLocked()

	f, err := os.Open(filePath)
	if err != nil {
		a.lastErr = fmt.Sprintf("audio not found: %v", err)
		return err
	}
	p, err := audio.OpenStream(f)
	if err != nil {
		_ = f.Close()
		a.lastErr = fmt.Sprintf("decode audio failed: %v", err)
		return err
	}
	p.SetPreservesPitch(true).SetVolume(a.volume).SetSpeed(a.speed)
	a.p = p
	a.path = filePath
	a.duration = p.Duration()
	a.lastErr = ""
	return nil
}

func (a *AudioPlayer) Close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closeLocked()
}

func (a *AudioPlayer) closeLocked() {
	a.seekGen++
	a.needsPrerol = false
	a.prerollActive = false
	if a.p != nil {
		a.p.Stop()
		a.p.Close()
		a.p = nil
	}
	a.path = ""
	a.duration = 0
}

func (a *AudioPlayer) Play() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.p == nil {
		return
	}
	if a.needsPrerol {
		a.needsPrerol = false
		a.seekWithMuteLocked(a.p.Position())
		return
	}
	a.p.Play()
}

func (a *AudioPlayer) Pause() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.p != nil {
		a.p.Pause()
	}
}

func (a *AudioPlayer) Toggle() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.p == nil {
		return
	}
	if a.p.Playing() {
		a.p.Pause()
	} else if a.needsPrerol {
		a.needsPrerol = false
		a.seekWithMuteLocked(a.p.Position())
	} else {
		a.p.Play()
	}
}

func (a *AudioPlayer) Playing() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.p != nil && a.p.Playing()
}

func (a *AudioPlayer) Position() time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.p == nil {
		return 0
	}
	pos := a.p.Position()
	if a.prerollActive {
		if pos < a.prerollTarget {
			return a.prerollTarget
		}
		a.prerollActive = false
	}
	return pos
}

func (a *AudioPlayer) Duration() time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.p == nil {
		return 0
	}
	if d := a.p.Duration(); d > 0 {
		a.duration = d
	}
	return a.duration
}

func (a *AudioPlayer) Seek(d time.Duration) {
	a.mu.Lock()
	if a.p == nil {
		a.mu.Unlock()
		return
	}
	if d < 0 {
		d = 0
	}
	if a.duration > 0 && d > a.duration {
		d = a.duration
	}
	wasPlaying := a.p.Playing()
	if !wasPlaying {
		a.p.Seek(d)
		a.needsPrerol = true
		a.mu.Unlock()
		return
	}
	a.needsPrerol = false
	a.seekWithMuteLocked(d)
	a.mu.Unlock()
}

func (a *AudioPlayer) SeekAndPlay(d time.Duration) {
	a.mu.Lock()
	if a.p == nil {
		a.mu.Unlock()
		return
	}
	if d < 0 {
		d = 0
	}
	if a.duration > 0 && d > a.duration {
		d = a.duration
	}
	a.needsPrerol = false
	a.seekWithMuteLocked(d)
	a.mu.Unlock()
}

// seekWithMuteLocked mutes output for ~65ms across an MP3 seek so go-mp3's initial
// bit-reservoir frames decode silently (eliminating the brief "chirp/scratch" artifact),
// while pre-rolling 65ms early so the unmuted audio starts right on target.
func (a *AudioPlayer) seekWithMuteLocked(target time.Duration) {
	const preroll = 65 * time.Millisecond
	seekPos := target - preroll
	if seekPos < 0 {
		seekPos = 0
	}
	a.seekGen++
	gen := a.seekGen
	a.prerollActive = true
	a.prerollTarget = target
	p := a.p
	p.SetVolume(0)
	p.Pause()
	p.Seek(seekPos)
	p.Play()
	go func() {
		time.Sleep(preroll)
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.seekGen == gen && a.p == p && a.p != nil {
			a.p.SetVolume(a.volume)
		}
	}()
}

func (a *AudioPlayer) SetVolume(v float64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	a.volume = v
	if a.p != nil {
		a.p.SetVolume(v)
	}
}

func (a *AudioPlayer) Volume() float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.volume
}

func (a *AudioPlayer) SetSpeed(s float64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.speed = s
	if a.p != nil {
		a.p.SetSpeed(s)
	}
}

func (a *AudioPlayer) Speed() float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.speed
}

func (a *AudioPlayer) Error() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastErr
}

// ProbeDuration inspects an audio file's duration without starting playback.
func ProbeDuration(filePath string) time.Duration {
	f, err := os.Open(filePath)
	if err != nil {
		return 0
	}
	p, err := audio.OpenStream(f)
	if err != nil {
		_ = f.Close()
		return 0
	}
	d := p.Duration()
	p.Close()
	_ = f.Close()
	return d
}
