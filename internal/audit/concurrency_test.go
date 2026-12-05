// 本文件测试审计并发写入与关闭故障。
package audit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestFileLoggerConcurrentWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.log")
	l, err := OpenFile(path, 1024, 200)
	if err != nil {
		t.Fatal(err)
	}
	const workers, per = 8, 100
	var wg sync.WaitGroup
	errs := make(chan error, workers*per)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < per; i++ {
				if err := l.Log(Event{Service: "test", Event: "concurrent", Credential: "c" + strconv.Itoa(id)}); err != nil {
					errs <- err
					return
				}
			}
		}(w)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	total := 0
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "audit.log" && !strings.HasPrefix(entry.Name(), "audit.log.") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(filepath.Dir(path), entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(data)), string(byte(10))) {
			if line == "" {
				continue
			}
			if !json.Valid([]byte(line)) {
				t.Fatalf("%s: invalid JSON line %q", entry.Name(), line)
			}
			total++
		}
	}
	if total != workers*per {
		t.Fatalf("lines = %d, want %d", total, workers*per)
	}
}

func TestFileLoggerTwoInstances(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("neca is Linux-only; Windows lock is non-blocking")
	}
	path := filepath.Join(t.TempDir(), "audit.log")
	a, err := OpenFile(path, 512, 200)
	if err != nil {
		t.Fatal(err)
	}
	b, err := OpenFile(path, 512, 200)
	if err != nil {
		t.Fatal(err)
	}
	const per = 100
	var wg sync.WaitGroup
	errs := make(chan error, per*2)
	run := func(l *FileLogger) {
		defer wg.Done()
		for i := 0; i < per; i++ {
			if err := l.Log(Event{Service: "test", Event: "cross"}); err != nil {
				errs <- err
				return
			}
		}
	}
	wg.Add(2)
	go run(a)
	go run(b)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	_ = a.Close()
	_ = b.Close()
	total := 0
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "audit.log" && !strings.HasPrefix(entry.Name(), "audit.log.") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(filepath.Dir(path), entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(data)), string(byte(10))) {
			if line == "" {
				continue
			}
			if !json.Valid([]byte(line)) {
				t.Fatalf("%s: invalid line %q", entry.Name(), line)
			}
			total++
		}
	}
	if total != per*2 {
		t.Fatalf("lines=%d want=%d", total, per*2)
	}
}

func TestFileLoggerConcurrentCleanup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.log")
	l, err := OpenFile(path, 256, 3)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				_ = l.Log(Event{Service: "test", Event: "cleanup"})
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			l.Cleanup()
		}
	}()
	wg.Wait()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestFileLoggerClosedWrite(t *testing.T) {
	l, err := OpenFile(filepath.Join(t.TempDir(), "audit.log"), 0, 3)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if err := l.Log(Event{Service: "test", Event: "after_close"}); err == nil {
		t.Fatal("expected error after close")
	}
}
