package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/fatih/color"
	"github.com/mattn/go-isatty"
	"github.com/pachimsh/cli/internal/api"
	"github.com/pachimsh/cli/internal/ui"
)

// Process exit codes. Scripts and CI rely on these; do not renumber.
const (
	ExitOK           = 0
	ExitError        = 1 // generic failure, cancelled, not initialized
	ExitUsage        = 2 // bad flags/arguments, or a prompt needed in non-interactive mode
	ExitAuth         = 3 // not logged in, token rejected (401/403)
	ExitDeployFailed = 4 // the deployment ran and failed on the server
	ExitTimeout      = 5 // gave up waiting (deploy poll timeout, API unreachable)
	ExitInterrupted  = 130
)

// exitError carries a message and a process exit code up to Execute.
type exitError struct {
	Code  int
	Msg   string
	Err   error // optional underlying error (API errors are printed with their hints)
	Quiet bool  // message already shown to the user; print nothing more
}

func (e *exitError) Error() string {
	switch {
	case e.Msg != "" && e.Err != nil:
		return e.Msg + ": " + e.Err.Error()
	case e.Msg != "":
		return e.Msg
	case e.Err != nil:
		return e.Err.Error()
	}
	return "error"
}

func (e *exitError) Unwrap() error { return e.Err }

func failf(code int, format string, args ...any) error {
	return &exitError{Code: code, Msg: fmt.Sprintf(format, args...)}
}

// failAPI wraps an API/network error, choosing the exit code from the HTTP status.
func failAPI(title string, err error) error {
	// Already a finished CLI error (e.g. the approval flow); do not wrap it twice.
	var ee *exitError
	if errors.As(err, &ee) {
		return err
	}

	return &exitError{Code: exitCodeFor(err), Msg: title, Err: err}
}

// failSilent exits with a code without printing anything more.
func failSilent(code int) error {
	return &exitError{Code: code, Quiet: true}
}

var (
	errNotLoggedIn      = failf(ExitAuth, "You are not logged in. Run: pachim login")
	errNotInitialized   = failf(ExitError, "Project not initialized. Run: pachim init")
	errCancelled        = failf(ExitError, "Cancelled.")
	errNoConfiguredSite = failf(ExitError, "No sites configured. Run: pachim init")
)

func exitCodeFor(err error) int {
	var ee *exitError
	if errors.As(err, &ee) {
		return ee.Code
	}
	if apiErr, ok := api.AsAPIError(err); ok {
		switch apiErr.StatusCode {
		case 401, 403:
			return ExitAuth
		}
	}
	return ExitError
}

// reportError prints err to stderr in the same style commands used before.
func reportError(err error) {
	var ee *exitError
	isExit := errors.As(err, &ee)
	if isExit && ee.Quiet {
		return
	}

	if jsonFlag {
		_ = printJSON(map[string]any{"ok": false, "error": err.Error(), "exit_code": exitCodeFor(err)})
		return
	}

	if isExit {
		if ee.Err != nil {
			if _, ok := api.AsAPIError(ee.Err); ok {
				ui.PrintAPIError(ee.Msg, ee.Err)
				return
			}
		}
		printErrorLine(ee.Error())
		return
	}

	if _, ok := api.AsAPIError(err); ok {
		ui.PrintAPIError("", err)
		return
	}

	printErrorLine(err.Error())
}

func printErrorLine(msg string) {
	lines := strings.SplitN(msg, "\n", 2)
	color.New(color.FgRed).Fprintln(os.Stderr, lines[0])
	if len(lines) == 2 {
		fmt.Fprintln(os.Stderr, lines[1])
	}
}

// isInteractive reports whether we may prompt: stdin is a terminal, not CI,
// and the user did not ask for machine output.
func isInteractive() bool {
	if jsonFlag || os.Getenv("CI") != "" || os.Getenv("PACHIM_NON_INTERACTIVE") != "" {
		return false
	}
	fd := os.Stdin.Fd()
	return isatty.IsTerminal(fd) || isatty.IsCygwinTerminal(fd)
}

// errNeedsConfirmation is returned when a prompt would be required but we cannot ask.
func errNeedsConfirmation(what string) error {
	return failf(ExitUsage, "%s needs confirmation, but this is not an interactive terminal. Re-run with --yes (and --force if needed).", what)
}
