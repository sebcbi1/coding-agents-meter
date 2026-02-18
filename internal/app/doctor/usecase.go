package doctor

import (
	"context"
	"sync"
	"time"
)

type ResultStatus string

const (
	ResultStatusOK    ResultStatus = "ok"
	ResultStatusWarn  ResultStatus = "warn"
	ResultStatusError ResultStatus = "error"
)

type Result struct {
	ProviderID string       `json:"provider_id"`
	Status     ResultStatus `json:"status"`
	Message    string       `json:"message"`
}

type Checker interface {
	ID() string
	Check(ctx context.Context) Result
}

type UseCase struct {
	Checkers        []Checker
	TimeoutPerCheck time.Duration
}

func (u UseCase) Execute(ctx context.Context) []Result {
	results := make([]Result, len(u.Checkers))

	var wg sync.WaitGroup
	wg.Add(len(u.Checkers))

	for idx, checker := range u.Checkers {
		idx := idx
		checker := checker

		go func() {
			defer wg.Done()

			checkCtx := ctx
			cancel := func() {}
			if u.TimeoutPerCheck > 0 {
				checkCtx, cancel = context.WithTimeout(ctx, timeoutForChecker(checker.ID(), u.TimeoutPerCheck))
			}
			defer cancel()

			result := checker.Check(checkCtx)
			if result.ProviderID == "" {
				result.ProviderID = checker.ID()
			}

			results[idx] = result
		}()
	}

	wg.Wait()
	return results
}

func timeoutForChecker(checkerID string, base time.Duration) time.Duration {
	if checkerID == "claude-code" && base < 20*time.Second {
		return 20 * time.Second
	}

	if checkerID == "gemini" && base < 20*time.Second {
		return 20 * time.Second
	}

	return base
}
