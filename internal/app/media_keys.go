package app

import (
	"log"
	"runtime"
	"slices"

	"github.com/egoist/mygo"
)

// mediaKey is a key of a multimedia keyboard, as the settings' 多媒体键盘
// group has it: its switch, the commands the system's media controls send
// for it, and the key as the shortcut registry names it.
type mediaKey struct {
	id, label string
	cmd       mygo.MediaCommand
	key       string
	do        func(a *app)
}

// mediaKeys are the keys of a multimedia keyboard, each with its switch,
// on by default. The switch stands for the key and for the system's media
// controls alike (mediaCommandOn); on Windows, where the shortcut registry
// knows the keys, Cloudy takes each key that is on as its own global key
// (applyMediaKeys). The volume keys are left to the system: they are its
// volume, which Cloudy does not change.
var mediaKeys = []mediaKey{
	{"media-play", "播放/暂停", mygo.MediaPlay | mygo.MediaPause, "MediaPlayPause", func(a *app) { a.pl.TogglePlay() }},
	{"media-prev", "上一首", mygo.MediaPrevious, "MediaPreviousTrack", func(a *app) { a.pl.Prev() }},
	{"media-next", "下一首", mygo.MediaNext, "MediaNextTrack", func(a *app) { a.pl.Next() }},
}

// mediaKeysTaken is whether the shortcut registry has the keys of a
// multimedia keyboard: Windows does, as VK_MEDIA_PLAY_PAUSE and its kin.
// Elsewhere the system carries the keys with its media controls.
var mediaKeysTaken = runtime.GOOS == "windows"

// applyMediaKeys takes the media keys that are on as Cloudy's own, or lets
// them go. A key another app holds is taken, as a shortcut's are.
func (a *app) applyMediaKeys() {
	if !mediaKeysTaken {
		return
	}
	for _, k := range mediaKeys {
		if a.mediaKeyOff(k.id) {
			continue // turned off by the listener: no key, none taken
		}
		do := k.do
		err := registerShortcut(k.key, func() {
			do(a)
			a.syncThumbs()
			a.redraw()
		})
		if err != nil {
			a.keys.taken[k.id] = true
			log.Printf("media key %s: %v", k.key, err)
			continue
		}
		a.keys.held = append(a.keys.held, k.key)
	}
}

// mediaKeyOff reports whether the listener turned the media key id off.
func (a *app) mediaKeyOff(id string) bool {
	return slices.Contains(a.settings.MediaKeysOff, id)
}

// setMediaKeyOff turns a media key off, or back on: the system's media
// controls are told, and where Cloudy takes the keys, the key is let go or
// taken back.
func (a *app) setMediaKeyOff(id string, off bool) {
	offList := slices.DeleteFunc(slices.Clone(a.settings.MediaKeysOff), func(k string) bool { return k == id })
	if off {
		offList = append(offList, id)
	}
	a.settings.MediaKeysOff = offList
	a.settings.save()
	a.pl.MediaChanged()
	a.applyGlobalKeys()
	a.redraw()
}

// mediaCommandOn reports whether the listener left cmd, of the media keys
// and the system's media controls, on: a key's switch stands for both, and
// 播放/暂停's for play and for pause.
func (a *app) mediaCommandOn(cmd mygo.MediaCommand) bool {
	for _, k := range mediaKeys {
		if cmd&k.cmd != 0 {
			return !a.mediaKeyOff(k.id)
		}
	}
	return true
}
