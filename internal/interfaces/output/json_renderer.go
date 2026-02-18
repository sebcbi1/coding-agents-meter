package output

import (
	"encoding/json"

	"aiusage/internal/domain/usage"
)

func RenderJSON(report usage.Report, pretty bool) ([]byte, error) {
	if pretty {
		return json.MarshalIndent(report, "", "  ")
	}

	return json.Marshal(report)
}
