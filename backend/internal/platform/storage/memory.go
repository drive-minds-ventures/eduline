package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"sync"
	"time"
)

// Memory is a Store kept in this process, for tests. Presigned URLs are "memory://<key>", which nothing fetches;
// tests read objects back with Get.
type Memory struct {
	mu      sync.Mutex
	objects map[string][]byte
	meta    map[string]map[string]string
	modTime map[string]time.Time
}

func NewMemory() *Memory {
	return &Memory{
		objects: map[string][]byte{},
		meta:    map[string]map[string]string{},
		modTime: map[string]time.Time{},
	}
}

func (m *Memory) Put(_ context.Context, key string, content io.Reader, _ int64, _ string) error {
	return m.PutWithMeta(context.Background(), key, content, 0, "", nil)
}

func (m *Memory) PutWithMeta(_ context.Context, key string, content io.Reader, _ int64, _ string, meta map[string]string) error {
	b, err := io.ReadAll(content)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objects[key] = b
	m.modTime[key] = time.Now().UTC()
	if meta != nil {
		m.meta[key] = maps.Clone(meta)
	} else {
		delete(m.meta, key)
	}
	return nil
}

func (m *Memory) PresignPut(_ context.Context, key string, _ time.Duration) (string, error) {
	return "memory://" + key, nil
}

func (m *Memory) PresignGet(_ context.Context, key string, _ time.Duration) (string, error) {
	return "memory://" + key, nil
}

func (m *Memory) PresignGetWithType(_ context.Context, key string, _ time.Duration, _ string) (string, error) {
	return "memory://" + key, nil
}

func (m *Memory) Get(_ context.Context, key string, max int64) ([]byte, error) {
	m.mu.Lock()
	b, ok := m.objects[key]
	m.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("storage: no object %q", key)
	}
	return readMax(bytes.NewReader(b), max)
}

type readSeekCloser struct{ *bytes.Reader }

func (readSeekCloser) Close() error { return nil }

func (m *Memory) Open(_ context.Context, key string) (io.ReadSeekCloser, ObjectInfo, error) {
	m.mu.Lock()
	b, ok := m.objects[key]
	mt := m.modTime[key]
	cp := append([]byte(nil), b...)
	m.mu.Unlock()
	if !ok {
		return nil, ObjectInfo{}, ErrNotFound
	}
	return readSeekCloser{bytes.NewReader(cp)}, ObjectInfo{Size: int64(len(cp)), ModTime: mt}, nil
}

func (m *Memory) Meta(key string) map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return maps.Clone(m.meta[key])
}

func (m *Memory) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objects, key)
	delete(m.meta, key)
	delete(m.modTime, key)
	return nil
}

func (m *Memory) Size(_ context.Context, key string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.objects[key]
	if !ok {
		return 0, fmt.Errorf("storage: no object %q", key)
	}
	return int64(len(b)), nil
}

// Keys lists the stored keys (tests).
func (m *Memory) Keys() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, 0, len(m.objects))
	for k := range m.objects {
		out = append(out, k)
	}
	return out
}
