package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const (
	sessionKeyPrefix = "session:"
	// userSessionsKeyPrefix names a sorted set per user of their session ids,
	// scored by expiry, so that DeleteUser finds them without a scan.
	userSessionsKeyPrefix = "user_sessions:"
)

type redisSessionStore struct {
	client redisClient
	health *redisHealth
}

func NewRedisSessionStore(url string) (SessionStore, error) {
	health := &redisHealth{store: "session"}
	client, err := newRedisClient(url)
	if err != nil {
		return nil, err
	}
	return &redisSessionStore{client: client, health: health}, nil
}

func (s *redisSessionStore) key(id string) string {
	return sessionKeyPrefix + id
}

func (s *redisSessionStore) userKey(userID uuid.UUID) string {
	return userSessionsKeyPrefix + userID.String()
}

func (s *redisSessionStore) Create(userID uuid.UUID, ttl time.Duration, userAgent, ip string) (Session, error) {
	now := time.Now()
	sess := Session{
		ID:        NewState(),
		UserID:    userID,
		ExpiresAt: now.Add(ttl),
		CreatedAt: now,
		UserAgent: userAgent,
		IP:        ip,
	}
	data, err := json.Marshal(sess)
	if err != nil {
		return Session{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), redisTimeout)
	defer cancel()
	if err := s.health.observe(s.client.Set(ctx, s.key(sess.ID), data, ttl).Err()); err != nil {
		return Session{}, fmt.Errorf("auth: redis set session: %w", err)
	}
	if err := s.index(ctx, sess, ttl, now); err != nil {
		return Session{}, fmt.Errorf("auth: redis index session: %w", err)
	}
	return sess, nil
}

// index adds the session to its user's set, drops the expired ones from it and
// lets the set live as long as its longest session.
func (s *redisSessionStore) index(ctx context.Context, sess Session, ttl time.Duration, now time.Time) error {
	key := s.userKey(sess.UserID)
	if err := s.health.observe(s.client.ZAdd(ctx, key, redis.Z{Score: float64(sess.ExpiresAt.Unix()), Member: sess.ID}).Err()); err != nil {
		return err
	}
	if err := s.health.observe(s.client.ZRemRangeByScore(ctx, key, "-inf", "("+strconv.FormatInt(now.Unix(), 10)).Err()); err != nil {
		return err
	}
	left, err := s.client.PTTL(ctx, key).Result()
	if err := s.health.observe(err); err != nil {
		return err
	}
	if left >= ttl {
		return nil
	}
	return s.health.observe(s.client.PExpire(ctx, key, ttl).Err())
}

func (s *redisSessionStore) Get(id string) (Session, error) {
	ctx, cancel := context.WithTimeout(context.Background(), redisTimeout)
	defer cancel()
	data, err := s.client.Get(ctx, s.key(id)).Bytes()
	err = s.health.observe(err)
	if errors.Is(err, redis.Nil) {
		return Session{}, ErrSessionNotFound
	}
	if err != nil {
		return Session{}, fmt.Errorf("auth: redis get session: %w", err)
	}
	var sess Session
	if err := json.Unmarshal(data, &sess); err != nil {
		return Session{}, err
	}
	if time.Now().After(sess.ExpiresAt) {
		_ = s.client.Del(ctx, s.key(id)).Err()
		return Session{}, ErrSessionNotFound
	}
	return sess, nil
}

// Delete leaves the id in the user's set; DeleteUser deletes a key that is
// gone already without harm, and the next Create of the user prunes it once
// it has expired.
func (s *redisSessionStore) Delete(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), redisTimeout)
	defer cancel()
	return s.health.observe(s.client.Del(ctx, s.key(id)).Err())
}

func (s *redisSessionStore) DeleteUser(userID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(context.Background(), redisTimeout)
	defer cancel()
	key := s.userKey(userID)
	ids, err := s.client.ZRange(ctx, key, 0, -1).Result()
	if err := s.health.observe(err); err != nil {
		return fmt.Errorf("auth: redis list sessions of user: %w", err)
	}
	keys := make([]string, 0, len(ids)+1)
	for _, id := range ids {
		keys = append(keys, s.key(id))
	}
	keys = append(keys, key)
	if err := s.health.observe(s.client.Del(ctx, keys...).Err()); err != nil {
		return fmt.Errorf("auth: redis delete sessions of user: %w", err)
	}
	return nil
}

func (s *redisSessionStore) Stop() {
	_ = s.client.Close()
}
