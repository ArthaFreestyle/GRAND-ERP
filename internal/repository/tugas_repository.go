package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// ErrTugasTidakAda means no task is stored under the id: never created, or expired.
var ErrTugasTidakAda = errors.New("tugas tidak ada")

// TugasRepository stores background tasks' state in Redis, the LoginThrottleRepository
// split: a dumb primitive holding bytes, while the usecase owns the shape and the rules.
// Redis rather than PostgreSQL because a task is a progress bar, not a record: it expires
// on its own, and whatever it did that matters lives in its own system.
type TugasRepository struct {
	Redis *redis.Client
}

func NewTugasRepository(client *redis.Client) *TugasRepository {
	return &TugasRepository{Redis: client}
}

func tugasKey(id string) string { return "tugas:" + id }

func tugasKunciKey(kunci string) string { return "tugas_kunci:" + kunci }

func (r *TugasRepository) Simpan(ctx context.Context, id string, isi []byte, ttl time.Duration) error {
	if err := r.Redis.Set(ctx, tugasKey(id), isi, ttl).Err(); err != nil {
		return fmt.Errorf("simpan tugas: %w", err)
	}

	return nil
}

func (r *TugasRepository) Ambil(ctx context.Context, id string) ([]byte, error) {
	isi, err := r.Redis.Get(ctx, tugasKey(id)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, ErrTugasTidakAda
		}

		return nil, fmt.Errorf("ambil tugas: %w", err)
	}

	return isi, nil
}

// Kunci claims kunci for task id. When another task holds it, ok is false and pemegang
// names that task. The TTL is what frees a lock whose process died mid-task.
func (r *TugasRepository) Kunci(ctx context.Context, kunci, id string, ttl time.Duration) (pemegang string, ok bool, err error) {
	ok, err = r.Redis.SetNX(ctx, tugasKunciKey(kunci), id, ttl).Result()
	if err != nil {
		return "", false, fmt.Errorf("kunci tugas: %w", err)
	}
	if ok {
		return id, true, nil
	}

	pemegang, err = r.Redis.Get(ctx, tugasKunciKey(kunci)).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return "", false, fmt.Errorf("baca kunci tugas: %w", err)
	}

	return pemegang, false, nil
}

// lepasKunciScript deletes the lock only while it still names this task, so a task that
// overran its TTL cannot free a lock a newer task has since taken.
var lepasKunciScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
	return redis.call("DEL", KEYS[1])
end
return 0`)

func (r *TugasRepository) LepasKunci(ctx context.Context, kunci, id string) error {
	if err := lepasKunciScript.Run(ctx, r.Redis, []string{tugasKunciKey(kunci)}, id).Err(); err != nil && !errors.Is(err, redis.Nil) {
		return fmt.Errorf("lepas kunci tugas: %w", err)
	}

	return nil
}
