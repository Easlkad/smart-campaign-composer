package redisstate

import "testing"

func TestAllProcessesCountTogether(t *testing.T) {
	client := newTestClient(t)
	first, second := NewLLMCalls(client), NewLLMCalls(client)
	for want, counter := range []*LLMCalls{first, second, first} {
		if got, err := counter.CountCall(t.Context()); err != nil || got != want+1 {
			t.Errorf("got %d, error %v, want %d", got, err, want+1)
		}
	}
	keys, err := client.Keys(t.Context(), "llm:calls:*").Result()
	if err != nil || len(keys) == 0 {
		t.Fatalf("got keys %v, error %v", keys, err)
	}
	if left := client.TTL(t.Context(), keys[0]).Val(); left <= 0 {
		t.Error("the count is kept forever")
	}
}
