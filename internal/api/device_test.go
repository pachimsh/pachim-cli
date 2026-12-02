package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDeviceFlowHappyPath(t *testing.T) {
	polls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/cli/device/code":
			_, _ = w.Write([]byte(`{"data":{"device_code":"dc","user_code":"ABCD-2345","verification_uri":"https://p/cli/authorize","verification_uri_complete":"https://p/cli/authorize?code=ABCD-2345","expires_in":600,"interval":1}}`))
		case "/cli/device/token":
			polls++
			if polls == 1 {
				w.WriteHeader(400)
				_, _ = w.Write([]byte(`{"status":"error","error":"authorization_pending","message":"wait"}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":{"token":"tok","user":{"name":"N","email":"e@x.y"}}}`))
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "")

	code, err := c.RequestDeviceCode("laptop", "1.0")
	if err != nil || code.UserCode != "ABCD-2345" || code.Interval != 1 {
		t.Fatalf("unexpected code response: %+v %v", code, err)
	}

	_, err = c.PollDeviceToken("dc")
	var de *DeviceError
	if !errors.As(err, &de) || de.Code != "authorization_pending" {
		t.Fatalf("expected authorization_pending, got %v", err)
	}

	resp, err := c.PollDeviceToken("dc")
	if err != nil || resp.Token != "tok" || resp.User.Email != "e@x.y" {
		t.Fatalf("unexpected token response: %+v %v", resp, err)
	}
}

func TestDeviceFlowUnsupportedOnOldServers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	}))
	defer srv.Close()

	_, err := NewClient(srv.URL, "").RequestDeviceCode("laptop", "1.0")
	if !errors.Is(err, ErrDeviceFlowUnsupported) {
		t.Fatalf("expected ErrDeviceFlowUnsupported, got %v", err)
	}
}
