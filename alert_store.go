package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

func alertSource(c Config) string {
	source := c.Source
	if c.Deye != nil && c.Source == "deye" {
		source += ":" + c.Deye.Region + ":" + c.Deye.Serial
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(source)))
}

func loadAlerts(path, source string) (alertState, error) {
	empty := alertState{Source: source}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return empty, nil
	}
	if err != nil {
		return empty, err
	}
	var state alertState
	if err = json.Unmarshal(data, &state); err != nil {
		return empty, err
	}
	if state.Source != source {
		return empty, nil
	}
	return state, nil
}

func saveAlerts(path string, state alertState) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".alerts-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err = json.NewEncoder(file).Encode(state); err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(file.Name(), path); err != nil || runtime.GOOS == "windows" {
		return err
	}
	parent, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer parent.Close()
	return parent.Sync()
}
