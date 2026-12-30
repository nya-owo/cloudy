package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// One data directory per running app. Only verified files change paths.
var active struct {
	sync.RWMutex
	dir string
	Report
}

// markerLock is held while a save updates the migration marker. Path does
// not wait for it: it is asked on the main thread, and the marker is
// written to the disk meanwhile.
var markerLock sync.Mutex

// Use selects the files committed by Migrate, even after a partial failure.
func Use(dir string, report Report) {
	if report.Err != nil {
		report = Report{}
		if ReadJSON(filepath.Join(Dir(dir), markerName), &report) != nil || report.Schema != 2 || report.Files == nil {
			return
		}
	}
	active.Lock()
	defer active.Unlock()
	active.dir, active.Report = dir, report
}

// Path returns the file to read. An existing unconverted file stays in place.
func Path(path string) string {
	active.RLock()
	defer active.RUnlock()
	if active.dir == "" || path == "" {
		return path
	}
	name, err := filepath.Rel(active.dir, path)
	if err != nil || !filepath.IsLocal(name) {
		return path
	}
	dest := filepath.Join(Dir(active.dir), name)
	m, found := active.Files[filepath.ToSlash(name)]
	if !found {
		// An interrupted conversion can leave a v2 file without its
		// marker. Only create new records where neither file exists.
		if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
			return path
		}
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			return path
		}
	} else if !m.Migrated || m.Reason != "" {
		return path
	}
	return dest
}

// Save writes the full record first, then the subset an older app can read.
func Save(path string, current, old any) error {
	dest := Path(path)
	if dest != path {
		if err := Keep(dest); err != nil {
			return err // nor the older copy, which lacks as much
		}
		if err := WriteJSON(dest, current); err != nil {
			return errors.Join(err, WriteJSON(path, old))
		}
	}
	if err := WriteJSON(path, old); err != nil {
		return err
	}
	if dest == path {
		return nil
	}
	markerLock.Lock()
	defer markerLock.Unlock()
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	active.Lock()
	marker := filepath.Join(Dir(active.dir), markerName)
	rel, _ := filepath.Rel(active.dir, path)
	name := filepath.ToSlash(rel)
	// Our rollback copy is the new baseline for detecting edits by 1.5.
	previous, exists := active.Files[name]
	entry := previous
	if !exists {
		entry.Migrated, entry.When = true, time.Now().UTC()
	}
	entry.Size, entry.MTime = info.Size(), info.ModTime().UTC()
	active.Files[name] = entry
	report, err := json.Marshal(active.Report)
	active.Unlock()
	if err == nil {
		err = WriteJSON(marker, json.RawMessage(report))
	}
	if err != nil {
		active.Lock()
		defer active.Unlock()
		if exists {
			active.Files[name] = previous
		} else {
			delete(active.Files, name)
		}
	}
	return err
}

// Weeks lists migrated weeks by their original paths, including weeks
// whose only remaining copy is in v2.
func Weeks(dir string) []string {
	active.RLock()
	defer active.RUnlock()
	var files []string
	for name, m := range active.Files {
		if m.Migrated && m.Reason == "" && filepath.Join(active.dir, filepath.Dir(name)) == dir {
			if ok, _ := filepath.Match("week-*.json", filepath.Base(name)); ok {
				files = append(files, filepath.Join(active.dir, name))
			}
		}
	}
	return files
}
