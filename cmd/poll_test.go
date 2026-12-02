package cmd

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pachimsh/cli/internal/api"
)

func fastPolling(t *testing.T) {
	t.Helper()
	savedInterval, savedMax, savedErrs, savedTimeout, savedQuiet := pollInterval, pollMaxInterval, pollMaxConsecutiveErrs, pushTimeoutFlag, quietFlag
	pollInterval, pollMaxInterval, pollMaxConsecutiveErrs = time.Millisecond, 2*time.Millisecond, 3
	pushTimeoutFlag = 2 * time.Second
	quietFlag = true
	t.Cleanup(func() {
		pollInterval, pollMaxInterval, pollMaxConsecutiveErrs, pushTimeoutFlag, quietFlag = savedInterval, savedMax, savedErrs, savedTimeout, savedQuiet
	})
}

// statusServer answers the deployment status endpoint with the given handler.
func statusServer(t *testing.T, handle func(call int64, w http.ResponseWriter)) (*api.Client, *int64) {
	t.Helper()
	var calls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		handle(atomic.AddInt64(&calls, 1), w)
	}))
	t.Cleanup(srv.Close)

	return api.NewClient(srv.URL, "token"), &calls
}

func exitCode(err error) int {
	if err == nil {
		return ExitOK
	}
	return exitCodeFor(err)
}

func TestPollDeploymentFailedExitsWithDeployFailed(t *testing.T) {
	fastPolling(t)
	client, _ := statusServer(t, func(call int64, w http.ResponseWriter) {
		status := "deploying"
		if call >= 2 {
			status = "failed"
		}
		fmt.Fprintf(w, `{"data":{"id":"D1","status":%q,"output":"step %d\n"}}`, status, call)
	})

	err := pollDeployment(client, "S1", "D1", false)
	if got := exitCode(err); got != ExitDeployFailed {
		t.Fatalf("exit code = %d (%v), want %d", got, err, ExitDeployFailed)
	}
}

func TestPollDeploymentFinishedExitsZero(t *testing.T) {
	fastPolling(t)
	client, _ := statusServer(t, func(call int64, w http.ResponseWriter) {
		fmt.Fprint(w, `{"data":{"id":"D1","status":"finished","output":"ok\n"}}`)
	})

	if err := pollDeployment(client, "S1", "D1", false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPollDeploymentStopsOnRevokedToken(t *testing.T) {
	fastPolling(t)
	client, calls := statusServer(t, func(call int64, w http.ResponseWriter) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"message":"Unauthenticated."}`)
	})

	err := pollDeployment(client, "S1", "D1", false)
	if got := exitCode(err); got != ExitAuth {
		t.Fatalf("exit code = %d (%v), want %d", got, err, ExitAuth)
	}
	if *calls != 1 {
		t.Fatalf("expected to stop after the first 401, made %d calls", *calls)
	}
}

func TestPollDeploymentGivesUpAfterRepeatedServerErrors(t *testing.T) {
	fastPolling(t)
	client, calls := statusServer(t, func(call int64, w http.ResponseWriter) {
		w.WriteHeader(http.StatusBadGateway)
	})

	err := pollDeployment(client, "S1", "D1", false)
	if got := exitCode(err); got != ExitTimeout {
		t.Fatalf("exit code = %d (%v), want %d", got, err, ExitTimeout)
	}
	if *calls != int64(pollMaxConsecutiveErrs) {
		t.Fatalf("calls = %d, want %d", *calls, pollMaxConsecutiveErrs)
	}
}

func TestPollDeploymentTimeout(t *testing.T) {
	fastPolling(t)
	pushTimeoutFlag = 50 * time.Millisecond
	client, _ := statusServer(t, func(call int64, w http.ResponseWriter) {
		fmt.Fprint(w, `{"data":{"id":"D1","status":"queued"}}`)
	})

	err := pollDeployment(client, "S1", "D1", false)
	if got := exitCode(err); got != ExitTimeout {
		t.Fatalf("exit code = %d (%v), want %d", got, err, ExitTimeout)
	}
}

func TestExitCodeFor(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{errNotLoggedIn, ExitAuth},
		{errNotInitialized, ExitError},
		{failAPI("x", &api.APIError{StatusCode: 403}), ExitAuth},
		{failAPI("x", &api.APIError{StatusCode: 422}), ExitError},
		{fmt.Errorf("wrapped: %w", &api.APIError{StatusCode: 401}), ExitAuth},
		{errors.New("plain"), ExitError},
		{failSilent(ExitDeployFailed), ExitDeployFailed},
	}

	for i, tc := range cases {
		if got := exitCodeFor(tc.err); got != tc.want {
			t.Errorf("case %d: exitCodeFor(%v) = %d, want %d", i, tc.err, got, tc.want)
		}
	}
}
