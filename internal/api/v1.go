package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// do sends a JSON request and maps HTTP errors like the other helpers.
func (c *Client) do(method, path string, payload interface{}) (*APIResponse, error) {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, c.BaseURL+path, body)
	if err != nil {
		return nil, err
	}

	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	c.applyAuthHeaders(req)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 400 {
		return nil, parseHTTPError(resp.StatusCode, raw)
	}

	var apiResp APIResponse
	if err := json.Unmarshal(raw, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &apiResp, nil
}

// ---- logs -----------------------------------------------------------------------------------

// SiteLog is the tail of one server-side log file.
type SiteLog struct {
	Content string `json:"content"`
}

// GetSiteLog returns the last lines of a site log (type e.g. laravel_log, nginx_error).
// lines must be between 100 and 4000 (server limits); 0 uses the server default.
func (c *Client) GetSiteLog(siteID, logType string, lines int) (*SiteLog, error) {
	q := url.Values{"type": {logType}}
	if lines > 0 {
		q.Set("lines", fmt.Sprint(lines))
	}

	resp, err := c.do("GET", fmt.Sprintf("/v1/sites/%s/logs?%s", url.PathEscape(siteID), q.Encode()), nil)
	if err != nil {
		return nil, err
	}

	var log SiteLog
	if err := json.Unmarshal(resp.Data, &log); err != nil {
		return nil, fmt.Errorf("failed to parse log: %w", err)
	}

	return &log, nil
}

// ---- rollback -------------------------------------------------------------------------------

// RollbackDeployment re-deploys the code of an earlier deployment.
func (c *Client) RollbackDeployment(siteID, deploymentID string, reloadFPM bool) error {
	_, err := c.do("POST",
		fmt.Sprintf("/v1/sites/%s/deployments/%s/rollback", url.PathEscape(siteID), url.PathEscape(deploymentID)),
		map[string]bool{"reload_fpm": reloadFPM})

	return err
}

// ---- commands (needs one-time approval) ----------------------------------------------------

// SiteCommand is one command executed on a site, with its (possibly truncated) output.
type SiteCommand struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Output string `json:"output"`
}

// GetSiteDirectory returns the absolute directory of the site on the server (/home/<user>/<domain>).
func (c *Client) GetSiteDirectory(siteID string) (string, error) {
	resp, err := c.do("GET", fmt.Sprintf("/v1/sites/%s", url.PathEscape(siteID)), nil)
	if err != nil {
		return "", err
	}

	var site struct {
		Domain  string `json:"domain"`
		SysUser string `json:"sys_user"`
	}
	if err := json.Unmarshal(resp.Data, &site); err != nil || site.Domain == "" || site.SysUser == "" {
		return "", fmt.Errorf("could not work out the site directory")
	}

	return "/home/" + site.SysUser + "/" + site.Domain, nil
}

// RunSiteCommand starts a command in dir (an absolute path inside the site directory) and returns its id.
func (c *Client) RunSiteCommand(siteID, command, dir string) (string, error) {
	resp, err := c.do("POST", fmt.Sprintf("/v1/sites/%s/commands", url.PathEscape(siteID)),
		map[string]string{"command": command, "path": dir})
	if err != nil {
		return "", err
	}

	var result struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(resp.Data, &result); err != nil || len(result.Result) == 0 {
		return "", fmt.Errorf("unexpected response while starting the command")
	}

	var id string
	if err := json.Unmarshal(result.Result, &id); err != nil {
		id = string(bytes.Trim(result.Result, `"`))
	}

	return id, nil
}

// ListSiteCommands returns the commands that ran on the site, oldest first.
func (c *Client) ListSiteCommands(siteID string) ([]SiteCommand, error) {
	resp, err := c.do("GET", fmt.Sprintf("/v1/sites/%s/commands", url.PathEscape(siteID)), nil)
	if err != nil {
		return nil, err
	}

	var commands []SiteCommand
	if err := json.Unmarshal(resp.Data, &commands); err != nil {
		return nil, fmt.Errorf("failed to parse commands: %w", err)
	}

	return commands, nil
}

// ---- environment (needs one-time approval) -------------------------------------------------

// GetSiteEnvironment returns the content of the site's .env file.
func (c *Client) GetSiteEnvironment(siteID string) (string, error) {
	resp, err := c.do("GET", fmt.Sprintf("/v1/sites/%s/environment", url.PathEscape(siteID)), nil)
	if err != nil {
		return "", err
	}

	var result struct {
		Content string `json:"content"`
	}
	if err := json.Unmarshal(resp.Data, &result); err != nil {
		return "", fmt.Errorf("failed to parse environment: %w", err)
	}

	return result.Content, nil
}

// ---- maintenance page -----------------------------------------------------------------------

// SuspensionOptions are the optional settings sent when the maintenance page is switched on.
type SuspensionOptions struct {
	Mode     string `json:"mode,omitempty"`
	Template string `json:"template,omitempty"`
	ResumeAt string `json:"resume_at,omitempty"`
	Title    string `json:"-"`
	Message  string `json:"-"`
}

// SetSiteSuspension turns the maintenance / suspended page on or off.
func (c *Client) SetSiteSuspension(siteID string, enable bool, opts SuspensionOptions) error {
	action := "disable"
	var payload interface{}

	if enable {
		action = "enable"

		body := map[string]interface{}{}
		if opts.Mode != "" {
			body["mode"] = opts.Mode
		}
		if opts.Template != "" {
			body["template"] = opts.Template
		}
		if opts.ResumeAt != "" {
			body["resume_at"] = opts.ResumeAt
		}

		settings := map[string]string{}
		if opts.Title != "" {
			settings["title"] = opts.Title
		}
		if opts.Message != "" {
			settings["message"] = opts.Message
		}
		if len(settings) > 0 {
			body["settings"] = settings
		}

		payload = body
	}

	_, err := c.do("POST", fmt.Sprintf("/v1/sites/%s/suspension/%s", url.PathEscape(siteID), action), payload)

	return err
}

// ---- CLI sessions ---------------------------------------------------------------------------

// CLISession is one device logged in with `pachim login`.
type CLISession struct {
	ID         string `json:"id"`
	DeviceName string `json:"device_name"`
	IP         string `json:"ip_address"`
	LastUsedAt string `json:"last_used_at"`
	ExpiresAt  string `json:"expires_at"`
	Current    bool   `json:"current"`
}

func (c *Client) ListCLISessions() ([]CLISession, error) {
	resp, err := c.do("GET", "/cli/sessions", nil)
	if err != nil {
		return nil, err
	}

	var sessions []CLISession
	if err := json.Unmarshal(resp.Data, &sessions); err != nil {
		return nil, fmt.Errorf("failed to parse sessions: %w", err)
	}

	return sessions, nil
}

func (c *Client) RevokeCLISession(id string) error {
	_, err := c.do("DELETE", "/cli/sessions/"+url.PathEscape(id), nil)

	return err
}

// ---- one-time approval of sensitive abilities -------------------------------------------------

// RequestElevation asks the panel to let this login use sensitive abilities.
// The user approves it in the browser; the returned code is polled with PollElevation.
func (c *Client) RequestElevation(clientVersion string) (*DeviceCode, error) {
	status, body, err := c.rawPost("/cli/elevate", map[string]string{"client_version": clientVersion})
	if err != nil {
		return nil, err
	}

	if status >= 400 {
		return nil, parseHTTPError(status, body)
	}

	var envelope struct {
		Data DeviceCode `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Data.DeviceCode == "" {
		return nil, fmt.Errorf("unexpected response from the server while requesting approval")
	}

	if envelope.Data.Interval <= 0 {
		envelope.Data.Interval = 5
	}

	return &envelope.Data, nil
}

// PollElevation returns nil once the user approved. While waiting it returns a *DeviceError
// (authorization_pending, slow_down, access_denied, expired_token).
func (c *Client) PollElevation(deviceCode string) error {
	status, body, err := c.rawPost("/cli/device/token", map[string]string{"device_code": deviceCode})
	if err != nil {
		return err
	}

	if status == http.StatusOK {
		var envelope struct {
			Data struct {
				Elevated bool `json:"elevated"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &envelope); err != nil || !envelope.Data.Elevated {
			return fmt.Errorf("unexpected response from the server while waiting for approval")
		}

		return nil
	}

	var deviceErr struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &deviceErr) == nil && deviceErr.Error != "" {
		return &DeviceError{Code: deviceErr.Error, Message: deviceErr.Message}
	}

	return parseHTTPError(status, body)
}
