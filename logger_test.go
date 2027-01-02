package main

import (
	"path/filepath"
	"sync"
	"testing"
)

func TestLoggerCloseConcurrent(t *testing.T) {
	l := NewLogger()
	l.ToFile(filepath.Join(t.TempDir(), "dev.log"))

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			l.Debug(' ', "msg %d", i)
		}
	}()
	go func() {
		defer wg.Done()
		l.Close()
	}()
	wg.Wait()
}
