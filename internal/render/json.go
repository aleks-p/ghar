package render

import (
	"encoding/json"
	"io"

	"github.com/aleks-p/ghar/internal/report"
)

// JSON writes the report as pretty-printed JSON.
func JSON(w io.Writer, r *report.Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}
