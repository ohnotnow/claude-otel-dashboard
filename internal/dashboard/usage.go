package dashboard

import (
	"context"
	"time"
)

const usageBuckets = 48

// Usage is spend, tokens and tool use over the last few hours.
type Usage struct {
	BucketSeconds int64       `json:"bucket_seconds"`
	Totals        Totals      `json:"totals"`
	Buckets       []Bucket    `json:"buckets"`
	Tools         []ToolUsage `json:"tools"`
}

// Totals adds up a stretch of time.
type Totals struct {
	Prompts             int64 `json:"prompts"`
	Requests            int64 `json:"requests"`
	ToolCalls           int64 `json:"tool_calls"`
	Failures            int64 `json:"failures"`
	CostMicros          int64 `json:"cost_micros"`
	InputTokens         int64 `json:"input_tokens"`
	OutputTokens        int64 `json:"output_tokens"`
	CacheReadTokens     int64 `json:"cache_read_tokens"`
	CacheCreationTokens int64 `json:"cache_creation_tokens"`
}

// Bucket is one bar of a chart.
type Bucket struct {
	StartsAt nanoseconds `json:"starts_at"`
	Totals
}

// ToolUsage is how much one tool was used.
type ToolUsage struct {
	Name       string `json:"name"`
	Calls      int64  `json:"calls"`
	Failures   int64  `json:"failures"`
	DurationMS int64  `json:"duration_ms"`
}

// Usage covers the hours up to now. A project of 0 means all of them.
func (s *Store) Usage(ctx context.Context, hours int, project int64, now time.Time) (Usage, error) {
	seconds := int64(hours) * 3600 / usageBuckets
	width := seconds * int64(time.Second)
	first := now.UnixNano()/width - usageBuckets + 1

	usage := Usage{BucketSeconds: seconds, Buckets: make([]Bucket, usageBuckets)}
	for i := range usage.Buckets {
		usage.Buckets[i].StartsAt = nanoseconds((first + int64(i)) * width)
	}

	type numbered struct {
		number int64
		Totals
	}
	totals, err := query(ctx, s.db, func(n *numbered) []any {
		return []any{
			&n.number, &n.Prompts, &n.Requests, &n.ToolCalls, &n.Failures, &n.CostMicros,
			&n.InputTokens, &n.OutputTokens, &n.CacheReadTokens, &n.CacheCreationTokens,
		}
	}, `SELECT e.occurred_at / ?1,
			COUNT(*) FILTER (WHERE e.name = 'user_prompt'),
			COUNT(*) FILTER (WHERE e.name = 'api_request'),
			COUNT(*) FILTER (WHERE e.name = 'tool_result'),
			COUNT(*) FILTER (WHERE e.failed),
			COALESCE(SUM(e.cost_micros)           FILTER (WHERE e.name = 'api_request'), 0),
			COALESCE(SUM(e.input_tokens)          FILTER (WHERE e.name = 'api_request'), 0),
			COALESCE(SUM(e.output_tokens)         FILTER (WHERE e.name = 'api_request'), 0),
			COALESCE(SUM(e.cache_read_tokens)     FILTER (WHERE e.name = 'api_request'), 0),
			COALESCE(SUM(e.cache_creation_tokens) FILTER (WHERE e.name = 'api_request'), 0)
		FROM events e JOIN sessions s ON s.id = e.session_id
		WHERE e.occurred_at >= ?2 AND ?3 IN (0, s.project_id)
		GROUP BY 1`, width, first*width, project)
	if err != nil {
		return usage, err
	}

	for _, bucket := range totals {
		usage.Totals.add(bucket.Totals)

		// A clock that runs ahead can date an event after the last bucket...
		if index := bucket.number - first; index < usageBuckets {
			usage.Buckets[index].Totals = bucket.Totals
		}
	}

	usage.Tools, err = query(ctx, s.db, func(t *ToolUsage) []any {
		return []any{&t.Name, &t.Calls, &t.Failures, &t.DurationMS}
	}, `SELECT COALESCE(e.tool_name, 'Unknown'), COUNT(*), COUNT(*) FILTER (WHERE e.failed), COALESCE(SUM(e.duration_ms), 0)
		FROM events e JOIN sessions s ON s.id = e.session_id
		WHERE e.name = 'tool_result' AND e.occurred_at >= ?1 AND ?2 IN (0, s.project_id)
		GROUP BY 1 ORDER BY 2 DESC, 1`, first*width, project)

	return usage, err
}

func (t *Totals) add(other Totals) {
	t.Prompts += other.Prompts
	t.Requests += other.Requests
	t.ToolCalls += other.ToolCalls
	t.Failures += other.Failures
	t.CostMicros += other.CostMicros
	t.InputTokens += other.InputTokens
	t.OutputTokens += other.OutputTokens
	t.CacheReadTokens += other.CacheReadTokens
	t.CacheCreationTokens += other.CacheCreationTokens
}
