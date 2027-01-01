package main

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"todo-calendar/internal/store"
)

// openCopy opens the app's own database at path. The first time, it is filled from the current app's
// database at source, which is only ever read.
func openCopy(source, path string) (*store.Store, error) {
	if a, err := os.Stat(source); err == nil {
		if b, err := os.Stat(path); err == nil && os.SameFile(a, b) {
			return nil, fmt.Errorf("%s is the current app's own data; refusing to open it", path)
		}
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if err := copyDB(source, path); err != nil {
			return nil, fmt.Errorf("copy your tasks: %w", err)
		}
	} else if err != nil {
		return nil, err
	}
	return store.Open(path)
}

// copyDB takes a consistent snapshot, including changes the current app has not yet merged into its main file.
func copyDB(source, path string) error {
	if _, err := os.Stat(source); errors.Is(err, os.ErrNotExist) {
		return nil // no current app data: start empty
	} else if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	from := url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(source), RawQuery: "mode=ro&_pragma=busy_timeout(5000)"}
	db, err := sql.Open("sqlite", from.String())
	if err != nil {
		return err
	}
	defer db.Close()

	// Written under another name first, so a failed copy is never mistaken for a finished one
	part := path + ".part"
	if err := os.Remove(part); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := db.Exec("VACUUM INTO ?", part); err != nil {
		return err
	}
	return os.Rename(part, path)
}
