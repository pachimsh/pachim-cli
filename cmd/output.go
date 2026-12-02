package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/fatih/color"
	"github.com/mattn/go-colorable"
)

var jsonFlag bool

// jsonOut is the real stdout. With --json, os.Stdout is pointed at stderr so
// that every human-readable line stays off the machine-readable stream.
var jsonOut io.Writer = os.Stdout

func initJSONFlag() {
	rootCmd.PersistentFlags().BoolVar(&jsonFlag, "json", false, "Print machine-readable JSON on stdout (human output goes to stderr)")
}

// enterJSONMode must run before any command output.
func enterJSONMode() {
	if !jsonFlag {
		return
	}
	jsonOut = os.Stdout
	os.Stdout = os.Stderr
	color.Output = colorable.NewColorableStderr()
	quietFlag = true
}

func printJSON(v any) error {
	enc := json.NewEncoder(jsonOut)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("failed to write JSON: %w", err)
	}
	return nil
}
