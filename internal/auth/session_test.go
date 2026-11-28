package auth

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// fakeRedis keeps strings and sorted sets in memory with Redis' expiry rules,
// enough for the session store.
type fakeRedis struct {
	mu      sync.Mutex
	strings map[string]string
	zsets   map[string]map[string]float64
	expires map[string]time.Time
}

func newFakeRedis() *fakeRedis {
	return &fakeRedis{strings: map[string]string{}, zsets: map[string]map[string]float64{}, expires: map[string]time.Time{}}
}

func (f *fakeRedis) expire(key string) {
	if at, ok := f.expires[key]; ok && !time.Now().Before(at) {
		delete(f.strings, key)
		delete(f.zsets, key)
		delete(f.expires, key)
	}
}

func (f *fakeRedis) Get(_ context.Context, key string) *redis.StringCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.expire(key)
	v, ok := f.strings[key]
	if !ok {
		return redis.NewStringResult("", redis.Nil)
	}
	return redis.NewStringResult(v, nil)
}

func (f *fakeRedis) GetDel(ctx context.Context, key string) *redis.StringCmd {
	cmd := f.Get(ctx, key)
	f.Del(ctx, key)
	return cmd
}

func (f *fakeRedis) Set(_ context.Context, key string, value any, expiration time.Duration) *redis.StatusCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch v := value.(type) {
	case []byte:
		f.strings[key] = string(v)
	case string:
		f.strings[key] = v
	}
	delete(f.expires, key)
	if expiration > 0 {
		f.expires[key] = time.Now().Add(expiration)
	}
	return redis.NewStatusResult("OK", nil)
}

func (f *fakeRedis) Del(_ context.Context, keys ...string) *redis.IntCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	var n int64
	for _, key := range keys {
		f.expire(key)
		_, s := f.strings[key]
		_, z := f.zsets[key]
		if s || z {
			n++
		}
		delete(f.strings, key)
		delete(f.zsets, key)
		delete(f.expires, key)
	}
	return redis.NewIntResult(n, nil)
}

func (f *fakeRedis) ZAdd(_ context.Context, key string, members ...redis.Z) *redis.IntCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.expire(key)
	if f.zsets[key] == nil {
		f.zsets[key] = map[string]float64{}
	}
	for _, m := range members {
		f.zsets[key][m.Member.(string)] = m.Score
	}
	return redis.NewIntResult(int64(len(members)), nil)
}

// ZRange supports the whole set only, which is all the store asks for.
func (f *fakeRedis) ZRange(_ context.Context, key string, _, _ int64) *redis.StringSliceCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.expire(key)
	var members []string
	for m := range f.zsets[key] {
		members = append(members, m)
	}
	slices.Sort(members)
	return redis.NewStringSliceResult(members, nil)
}

// ZRemRangeByScore supports "-inf" to an exclusive "(max", as the store sends.
func (f *fakeRedis) ZRemRangeByScore(_ context.Context, key, _, maxScore string) *redis.IntCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.expire(key)
	limit, err := strconv.ParseFloat(maxScore[1:], 64)
	if err != nil {
		return redis.NewIntResult(0, err)
	}
	var n int64
	for m, score := range f.zsets[key] {
		if score < limit {
			delete(f.zsets[key], m)
			n++
		}
	}
	return redis.NewIntResult(n, nil)
}

func (f *fakeRedis) PTTL(_ context.Context, key string) *redis.DurationCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.expire(key)
	_, s := f.strings[key]
	_, z := f.zsets[key]
	if !s && !z {
		return redis.NewDurationResult(-2, nil)
	}
	at, ok := f.expires[key]
	if !ok {
		return redis.NewDurationResult(-1, nil)
	}
	return redis.NewDurationResult(time.Until(at), nil)
}

func (f *fakeRedis) PExpire(_ context.Context, key string, expiration time.Duration) *redis.BoolCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.expires[key] = time.Now().Add(expiration)
	return redis.NewBoolResult(true, nil)
}

func (f *fakeRedis) Close() error { return nil }

func TestDeleteUserEndsOnlyTheirSessions(t *testing.T) {
	memory := NewMemorySessionStore()
	t.Cleanup(memory.Stop)
	stores := map[string]SessionStore{
		"memory": memory,
		"redis":  &redisSessionStore{client: newFakeRedis(), health: &redisHealth{store: "session"}},
	}
	for name, store := range stores {
		t.Run(name, func(t *testing.T) {
			leaving, staying := uuid.New(), uuid.New()
			var gone []Session
			for range 2 {
				sess, err := store.Create(leaving, time.Hour, "acme", "127.0.0.1")
				if err != nil {
					t.Fatal(err)
				}
				gone = append(gone, sess)
			}
			kept, err := store.Create(staying, time.Hour, "acme", "127.0.0.1")
			if err != nil {
				t.Fatal(err)
			}

			if err := store.DeleteUser(leaving); err != nil {
				t.Fatal(err)
			}
			for _, sess := range gone {
				if _, err := store.Get(sess.ID); !errors.Is(err, ErrSessionNotFound) {
					t.Errorf("session of the deleted user: err = %v, want ErrSessionNotFound", err)
				}
			}
			if _, err := store.Get(kept.ID); err != nil {
				t.Errorf("session of another user: %v", err)
			}
			if err := store.DeleteUser(uuid.New()); err != nil {
				t.Errorf("user without sessions: %v", err)
			}
		})
	}
}

func TestRedisUserIndexFollowsTheSessions(t *testing.T) {
	fake := newFakeRedis()
	store := &redisSessionStore{client: fake, health: &redisHealth{store: "session"}}
	user := uuid.New()
	key := store.userKey(user)

	long, err := store.Create(user, time.Hour, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(user, time.Minute, "", ""); err != nil {
		t.Fatal(err)
	}
	// A shorter session after a longer one must not cut the index short.
	if left := fake.PTTL(t.Context(), key).Val(); left < 59*time.Minute {
		t.Errorf("index expires in %s, want about an hour", left)
	}

	// An id whose session expired is pruned by the next Create.
	fake.mu.Lock()
	fake.zsets[key]["expired"] = float64(time.Now().Add(-time.Minute).Unix())
	fake.mu.Unlock()
	if _, err := store.Create(user, time.Hour, "", ""); err != nil {
		t.Fatal(err)
	}
	if ids := fake.ZRange(t.Context(), key, 0, -1).Val(); slices.Contains(ids, "expired") || !slices.Contains(ids, long.ID) || len(ids) != 3 {
		t.Errorf("index = %v, want the three live sessions", ids)
	}

	if err := store.DeleteUser(user); err != nil {
		t.Fatal(err)
	}
	if left := fake.PTTL(t.Context(), key).Val(); left != -2 {
		t.Errorf("index still there after DeleteUser: PTTL = %s", left)
	}
}
