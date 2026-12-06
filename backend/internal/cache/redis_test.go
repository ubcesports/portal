package cache

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestRedisCache(t *testing.T) (*RedisCache, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return NewRedisCache(client), mr
}

func TestRedisCacheMissReturnsFalse(t *testing.T) {
	c, _ := newTestRedisCache(t)

	var got []string
	hit, err := c.Get(context.Background(), "missing", &got)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if hit {
		t.Fatal("expected miss")
	}
}

func TestRedisCacheSetThenGetRoundTrips(t *testing.T) {
	c, _ := newTestRedisCache(t)
	ctx := context.Background()

	if err := c.Set(ctx, "key", []string{"basic", "premium"}, time.Minute); err != nil {
		t.Fatalf("set failed: %v", err)
	}

	var got []string
	hit, err := c.Get(ctx, "key", &got)
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if !hit {
		t.Fatal("expected hit")
	}
	if len(got) != 2 || got[0] != "basic" || got[1] != "premium" {
		t.Fatalf("unexpected value: %v", got)
	}
}

func TestRedisCacheSetAppliesTTL(t *testing.T) {
	c, mr := newTestRedisCache(t)

	if err := c.Set(context.Background(), "key", "value", 15*time.Minute); err != nil {
		t.Fatalf("set failed: %v", err)
	}
	if ttl := mr.TTL("key"); ttl != 15*time.Minute {
		t.Fatalf("expected 15m TTL, got %v", ttl)
	}
}

func TestRedisCacheDeleteRemovesKeys(t *testing.T) {
	c, _ := newTestRedisCache(t)
	ctx := context.Background()

	if err := c.Set(ctx, "a", "1", time.Minute); err != nil {
		t.Fatalf("set a failed: %v", err)
	}
	if err := c.Set(ctx, "b", "2", time.Minute); err != nil {
		t.Fatalf("set b failed: %v", err)
	}
	if err := c.Delete(ctx, "a", "b"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}

	var got string
	for _, key := range []string{"a", "b"} {
		hit, err := c.Get(ctx, key, &got)
		if err != nil {
			t.Fatalf("get %s failed: %v", key, err)
		}
		if hit {
			t.Fatalf("expected %s to be deleted", key)
		}
	}
}

func TestRedisCacheGetReturnsErrorWhenServerUnavailable(t *testing.T) {
	c, mr := newTestRedisCache(t)
	mr.Close()

	var got string
	if _, err := c.Get(context.Background(), "key", &got); err == nil {
		t.Fatal("expected error when redis is unavailable")
	}
}

func TestGetOrLoadWithRedisCachesResult(t *testing.T) {
	c, _ := newTestRedisCache(t)
	ctx := context.Background()
	loads := 0
	load := func(context.Context) ([]string, error) {
		loads++
		return []string{"basic"}, nil
	}

	for i := 0; i < 2; i++ {
		got, err := GetOrLoad(ctx, c, "key", time.Minute, load)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 1 || got[0] != "basic" {
			t.Fatalf("unexpected value: %v", got)
		}
	}
	if loads != 1 {
		t.Fatalf("expected one database load across two calls, got %d", loads)
	}
}

func TestGetOrLoadWithRedisFallsBackWhenServerDown(t *testing.T) {
	c, mr := newTestRedisCache(t)
	mr.Close()

	got, err := GetOrLoad(context.Background(), c, "key", time.Minute, func(context.Context) ([]string, error) {
		return []string{"fresh"}, nil
	})
	if err != nil {
		t.Fatalf("redis outage should not fail the request, got %v", err)
	}
	if len(got) != 1 || got[0] != "fresh" {
		t.Fatalf("expected loaded value, got %v", got)
	}
}
