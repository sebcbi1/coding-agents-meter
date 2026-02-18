package status

import (
	"context"
	"fmt"
	"sync"
	"time"

	"aiusage/internal/domain/usage"
)

type Provider interface {
	ID() string
	Collect(ctx context.Context, now time.Time, loc *time.Location) (usage.ProviderSnapshot, error)
}

type UseCase struct {
	Providers          []Provider
	TimeoutPerProvider time.Duration
	Timezone           string
	Clock              usage.Clock
}

func (u UseCase) Execute(ctx context.Context) (usage.Report, error) {
	if u.Clock == nil {
		return usage.Report{}, fmt.Errorf("clock is required")
	}

	loc, err := resolveLocation(u.Timezone)
	if err != nil {
		return usage.Report{}, err
	}

	now := u.Clock.Now()
	providers := make([]usage.ProviderSnapshot, len(u.Providers))

	var wg sync.WaitGroup
	wg.Add(len(u.Providers))

	for idx, provider := range u.Providers {
		idx := idx
		provider := provider

		go func() {
			defer wg.Done()

			providerCtx := ctx
			cancel := func() {}
			if u.TimeoutPerProvider > 0 {
				providerCtx, cancel = context.WithTimeout(ctx, timeoutForProvider(provider.ID(), u.TimeoutPerProvider))
			}
			defer cancel()

			snapshot, collectErr := provider.Collect(providerCtx, now, loc)
			if collectErr != nil {
				providers[idx] = usage.ProviderSnapshot{
					ID:      provider.ID(),
					Status:  usage.ProviderStatusError,
					Windows: nil,
					Error: &usage.ProviderError{
						Kind:    usage.ErrorKindCommand,
						Message: collectErr.Error(),
					},
				}
				return
			}

			if snapshot.ID == "" {
				snapshot.ID = provider.ID()
			}

			required := usage.RequiredWindowsForProvider(snapshot.ID)
			snapshot = usage.EnsureRequiredWindows(snapshot, required, "provider does not expose this window")

			providers[idx] = snapshot
		}()
	}

	wg.Wait()

	return usage.BuildReport(now.In(loc), loc.String(), providers), nil
}

func timeoutForProvider(providerID string, base time.Duration) time.Duration {
	if providerID == "claude-code" && base < 20*time.Second {
		return 20 * time.Second
	}

	if providerID == "gemini" && base < 20*time.Second {
		return 20 * time.Second
	}

	return base
}

func resolveLocation(timezone string) (*time.Location, error) {
	if timezone == "" {
		return time.Local, nil
	}

	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return nil, fmt.Errorf("invalid timezone %q: %w", timezone, err)
	}

	return loc, nil
}
