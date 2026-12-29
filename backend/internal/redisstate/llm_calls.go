package redisstate

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// LLMCalls counts the calls to the language model in each hour. It implements
// budget.Counter.
type LLMCalls struct{ client *redis.Client }

func NewLLMCalls(client *redis.Client) *LLMCalls { return &LLMCalls{client: client} }

func (c *LLMCalls) CountCall(ctx context.Context) (int, error) {
	key := "llm:calls:" + time.Now().UTC().Format("2006-01-02T15")
	var calls *redis.IntCmd
	_, err := c.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		calls = pipe.Incr(ctx, key)
		pipe.Expire(ctx, key, time.Hour)
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("count llm calls: %w", err)
	}
	return int(calls.Val()), nil
}
