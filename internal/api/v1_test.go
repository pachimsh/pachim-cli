package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

type seen struct {
	Method string
	Path   string
	Query  string
	Body   string
	WS     string
}

func newV1Server(t *testing.T, status int, response string) (*Client, *seen) {
	t.Helper()

	got := &seen{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*got = seen{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Body: string(body), WS: r.Header.Get(WorkspaceContextHeader)}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(srv.Close)

	c := NewClient(srv.URL, "tok")
	c.WorkspaceID = "ws1"

	return c, got
}

func TestGetSiteLogSendsTypeAndLines(t *testing.T) {
	c, got := newV1Server(t, 200, `{"data":{"content":"line1\nline2"}}`)

	log, err := c.GetSiteLog("site1", "laravel_log", 300)
	if err != nil || log.Content != "line1\nline2" {
		t.Fatalf("log=%v err=%v", log, err)
	}

	if got.Method != "GET" || got.Path != "/v1/sites/site1/logs" || got.Query != "lines=300&type=laravel_log" || got.WS != "ws1" {
		t.Fatalf("unexpected request: %+v", got)
	}
}

func TestRollbackAlwaysAsksToReloadFPM(t *testing.T) {
	c, got := newV1Server(t, 200, `{"message":"ok"}`)

	if err := c.RollbackDeployment("s", "d", true); err != nil {
		t.Fatal(err)
	}

	if got.Method != "POST" || got.Path != "/v1/sites/s/deployments/d/rollback" || got.Body != `{"reload_fpm":true}` {
		t.Fatalf("unexpected request: %+v", got)
	}
}

func TestRunSiteCommandReturnsTheCommandID(t *testing.T) {
	c, got := newV1Server(t, 200, `{"data":{"result":"01ABC"}}`)

	id, err := c.RunSiteCommand("s", "php artisan about", "/home/u/example.com")
	if err != nil || id != "01ABC" {
		t.Fatalf("id=%q err=%v", id, err)
	}

	var sent map[string]string
	_ = json.Unmarshal([]byte(got.Body), &sent)
	if sent["command"] != "php artisan about" || sent["path"] != "/home/u/example.com" || got.Path != "/v1/sites/s/commands" {
		t.Fatalf("unexpected request: %+v", got)
	}
}

func TestListSiteCommandsParsesOutput(t *testing.T) {
	c, _ := newV1Server(t, 200, `{"data":[{"id":"a","status":"finished","output":"hi"},{"id":"b","status":"running","output":null}]}`)

	cmds, err := c.ListSiteCommands("s")
	if err != nil || len(cmds) != 2 || cmds[0].Output != "hi" || cmds[1].Status != "running" {
		t.Fatalf("cmds=%+v err=%v", cmds, err)
	}
}

func TestEnvironmentAndElevationRequiredError(t *testing.T) {
	c, _ := newV1Server(t, 200, `{"data":{"content":"APP_KEY=x\n"}}`)
	if content, err := c.GetSiteEnvironment("s"); err != nil || content != "APP_KEY=x\n" {
		t.Fatalf("content=%q err=%v", content, err)
	}

	denied, _ := newV1Server(t, 403, `{"message":"needs approval","error":"elevation_required","required_ability":"environment:read"}`)
	if _, err := denied.GetSiteEnvironment("s"); !IsElevationRequired(err) {
		t.Fatalf("want elevation_required, got %v", err)
	}
}

func TestSuspensionEnableSendsOnlyGivenOptions(t *testing.T) {
	c, got := newV1Server(t, 200, `{"data":{}}`)

	if err := c.SetSiteSuspension("s", true, SuspensionOptions{Mode: "maintenance", Message: "back soon"}); err != nil {
		t.Fatal(err)
	}

	var sent map[string]any
	_ = json.Unmarshal([]byte(got.Body), &sent)

	if got.Path != "/v1/sites/s/suspension/enable" || sent["mode"] != "maintenance" {
		t.Fatalf("unexpected request: %+v", got)
	}
	if _, has := sent["resume_at"]; has {
		t.Fatal("unset options must not be sent")
	}
	if sent["settings"].(map[string]any)["message"] != "back soon" {
		t.Fatalf("settings missing: %v", sent)
	}

	if err := c.SetSiteSuspension("s", false, SuspensionOptions{}); err != nil || got.Path != "/v1/sites/s/suspension/disable" || got.Body != "" {
		t.Fatalf("disable: %+v err=%v", got, err)
	}
}

func TestElevationRequestAndPoll(t *testing.T) {
	c, got := newV1Server(t, 200, `{"data":{"device_code":"dc","user_code":"ABCD-2345","verification_uri":"https://p/cli/authorize","verification_uri_complete":"https://p/cli/authorize?code=ABCD-2345","expires_in":600,"interval":5}}`)

	device, err := c.RequestElevation("1.0")
	if err != nil || device.UserCode != "ABCD-2345" || got.Path != "/cli/elevate" {
		t.Fatalf("device=%+v err=%v got=%+v", device, err, got)
	}

	approved, _ := newV1Server(t, 200, `{"data":{"elevated":true}}`)
	if err := approved.PollElevation("dc"); err != nil {
		t.Fatalf("approved poll: %v", err)
	}

	pending, _ := newV1Server(t, 400, `{"error":"authorization_pending","message":"wait"}`)
	derr, ok := pending.PollElevation("dc").(*DeviceError)
	if !ok || derr.Code != "authorization_pending" {
		t.Fatalf("pending poll: %v", derr)
	}

	loginShaped, _ := newV1Server(t, 200, `{"data":{"token":"x"}}`)
	if err := loginShaped.PollElevation("dc"); err == nil {
		t.Fatal("a 200 without elevated=true must not count as approval")
	}
}

func TestSessionsListAndRevoke(t *testing.T) {
	c, got := newV1Server(t, 200, `{"data":[{"id":"1","device_name":"laptop","ip_address":"1.2.3.4","last_used_at":null,"expires_at":"2027-01-01T00:00:00+00:00","current":true}]}`)

	sessions, err := c.ListCLISessions()
	if err != nil || len(sessions) != 1 || !sessions[0].Current || sessions[0].DeviceName != "laptop" {
		t.Fatalf("sessions=%+v err=%v", sessions, err)
	}

	if err := c.RevokeCLISession("1"); err != nil || got.Method != "DELETE" || got.Path != "/cli/sessions/1" {
		t.Fatalf("revoke: %+v err=%v", got, err)
	}
}

func TestGetSiteDirectoryBuildsHomePath(t *testing.T) {
	c, got := newV1Server(t, 200, `{"data":{"domain":"clitest.sendak.ir","sys_user":"clitest"}}`)

	dir, err := c.GetSiteDirectory("s")
	if err != nil || dir != "/home/clitest/clitest.sendak.ir" || got.Path != "/v1/sites/s" {
		t.Fatalf("dir=%q err=%v got=%+v", dir, err, got)
	}

	bad, _ := newV1Server(t, 200, `{"data":{"domain":"x"}}`)
	if _, err := bad.GetSiteDirectory("s"); err == nil {
		t.Fatal("missing sys_user must be an error")
	}
}
