package cache

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

type fakeCache struct {
	values   map[string][]byte
	getErr   error
	setErr   error
	setCalls int
}

func (f *fakeCache) Get(_ context.Context, key string, dest any) (bool, error) {
	if f.getErr != nil {
		return false, f.getErr
	}
	data, ok := f.values[key]
	if !ok {
		return false, nil
	}
	return true, json.Unmarshal(data, dest)
}

func (f *fakeCache) Set(_ context.Context, key string, value any, _ time.Duration) error {
	f.setCalls++
	if f.setErr != nil {
		return f.setErr
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	f.values[key] = data
	return nil
}

func (f *fakeCache) Delete(_ context.Context, keys ...string) error {
	for _, key := range keys {
		delete(f.values, key)
	}
	return nil
}

func newFakeCache() *fakeCache {
	return &fakeCache{values: make(map[string][]byte)}
}

func TestGetOrLoadLoadsAndCachesOnMiss(t *testing.T) {
	c := newFakeCache()
	loads := 0
	load := func(context.Context) ([]string, error) {
		loads++
		return []string{"basic"}, nil
	}

	got, err := GetOrLoad(context.Background(), c, "key", time.Minute, load)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0] != "basic" {
		t.Fatalf("unexpected value: %v", got)
	}
	if loads != 1 || c.setCalls != 1 {
		t.Fatalf("expected one load and one set, got loads=%d sets=%d", loads, c.setCalls)
	}
}

func TestGetOrLoadSkipsLoadOnHit(t *testing.T) {
	c := newFakeCache()
	c.values["key"] = []byte(`["cached"]`)
	load := func(context.Context) ([]string, error) {
		t.Fatal("load should not run on a cache hit")
		return nil, nil
	}

	got, err := GetOrLoad(context.Background(), c, "key", time.Minute, load)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0] != "cached" {
		t.Fatalf("expected cached value, got %v", got)
	}
}

func TestGetOrLoadFallsBackWhenCacheReadFails(t *testing.T) {
	c := newFakeCache()
	c.getErr = errors.New("redis unavailable")

	got, err := GetOrLoad(context.Background(), c, "key", time.Minute, func(context.Context) ([]string, error) {
		return []string{"fresh"}, nil
	})
	if err != nil {
		t.Fatalf("cache read failure should not be returned, got %v", err)
	}
	if len(got) != 1 || got[0] != "fresh" {
		t.Fatalf("expected loaded value, got %v", got)
	}
}

func TestGetOrLoadReturnsValueWhenCacheWriteFails(t *testing.T) {
	c := newFakeCache()
	c.setErr = errors.New("redis unavailable")

	got, err := GetOrLoad(context.Background(), c, "key", time.Minute, func(context.Context) ([]string, error) {
		return []string{"fresh"}, nil
	})
	if err != nil {
		t.Fatalf("cache write failure should not be returned, got %v", err)
	}
	if len(got) != 1 || got[0] != "fresh" {
		t.Fatalf("expected loaded value, got %v", got)
	}
}

func TestGetOrLoadReturnsLoadErrorWithoutCaching(t *testing.T) {
	c := newFakeCache()
	loadErr := errors.New("database down")

	_, err := GetOrLoad(context.Background(), c, "key", time.Minute, func(context.Context) ([]string, error) {
		return nil, loadErr
	})
	if !errors.Is(err, loadErr) {
		t.Fatalf("expected load error, got %v", err)
	}
	if c.setCalls != 0 {
		t.Fatalf("expected no cache write after load error, got %d", c.setCalls)
	}
}
