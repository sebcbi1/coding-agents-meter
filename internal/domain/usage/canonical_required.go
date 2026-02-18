package usage

func RequiredWindowsForProvider(providerID string) []WindowID {
	switch providerID {
	case "claude-code", "codex":
		return []WindowID{WindowRolling5H, WindowWeekly}
	default:
		return nil
	}
}

func EnsureRequiredWindows(snapshot ProviderSnapshot, required []WindowID, reason string) ProviderSnapshot {
	if len(required) == 0 {
		if snapshot.Status == "" {
			snapshot.Status = ProviderStatusUnknown
		}
		return snapshot
	}

	if len(snapshot.Windows) == 0 {
		snapshot.Windows = []UsageWindow{}
	}

	existing := make(map[WindowID]struct{}, len(snapshot.Windows))
	for _, window := range snapshot.Windows {
		existing[window.Window] = struct{}{}
	}

	for _, requiredWindow := range required {
		if _, ok := existing[requiredWindow]; ok {
			continue
		}
		snapshot.Windows = append(snapshot.Windows, UnknownWindow(requiredWindow, reason))
	}

	if snapshot.Status == "" {
		snapshot.Status = ProviderStatusUnknown
	}

	return snapshot
}
