package ui

import (
	"fmt"
	"os"

	"github.com/fatih/color"
	"github.com/pachimsh/cli/internal/api"
)

var (
	errRed    = color.New(color.FgRed)
	errYellow = color.New(color.FgYellow)
)

// PrintAPIError writes a structured API error (with hints) to stderr.
func PrintAPIError(title string, err error) {
	w := os.Stderr

	if apiErr, ok := api.AsAPIError(err); ok {
		if title != "" {
			errRed.Fprintln(w, title)
		}

		if apiErr.Message != "" {
			fmt.Fprintf(w, "  %s\n", apiErr.Message)
		}

		for _, detail := range apiErr.Details {
			fmt.Fprintf(w, "  • %s\n", detail)
		}

		if len(apiErr.Hints) > 0 {
			fmt.Fprintln(w)
			errYellow.Fprintln(w, "What you can do:")
			for _, hint := range apiErr.Hints {
				fmt.Fprintf(w, "  → %s\n", hint)
			}
		}

		return
	}

	if title != "" {
		errRed.Fprintf(w, "%s: %s\n", title, err)
		return
	}

	errRed.Fprintln(w, err)
}
