package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// DeviceCode is the response of POST /cli/device/code (browser login).
type DeviceCode struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

// DeviceError is an OAuth-style device flow error returned while polling
// (authorization_pending, slow_down, expired_token, access_denied).
type DeviceError struct {
	Code    string
	Message string
}

func (e *DeviceError) Error() string {
	if e.Message != "" {
		return e.Message
	}

	return e.Code
}

// ErrDeviceFlowUnsupported means the API does not offer browser login
// (older server, or disabled); callers fall back to email/password.
var ErrDeviceFlowUnsupported = errors.New("browser login is not available on this server")

type UserInfo struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (c *Client) RequestDeviceCode(deviceName, clientVersion string) (*DeviceCode, error) {
	status, body, err := c.rawPost("/cli/device/code", map[string]string{
		"device_name":    deviceName,
		"client_version": clientVersion,
	})
	if err != nil {
		return nil, err
	}

	if status == http.StatusNotFound || status == http.StatusMethodNotAllowed {
		return nil, ErrDeviceFlowUnsupported
	}

	if status >= 400 {
		return nil, parseHTTPError(status, body)
	}

	var envelope struct {
		Data DeviceCode `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Data.DeviceCode == "" {
		return nil, fmt.Errorf("unexpected response from the server while starting browser login")
	}

	if envelope.Data.Interval <= 0 {
		envelope.Data.Interval = 5
	}

	return &envelope.Data, nil
}

// PollDeviceToken returns the token once the user approved the request in the
// browser. While waiting it returns a *DeviceError (authorization_pending, slow_down).
func (c *Client) PollDeviceToken(deviceCode string) (*LoginResponse, error) {
	status, body, err := c.rawPost("/cli/device/token", map[string]string{"device_code": deviceCode})
	if err != nil {
		return nil, err
	}

	if status == http.StatusOK {
		var envelope struct {
			Data LoginResponse `json:"data"`
		}
		if err := json.Unmarshal(body, &envelope); err != nil || envelope.Data.Token == "" {
			return nil, fmt.Errorf("unexpected response from the server while finishing browser login")
		}

		return &envelope.Data, nil
	}

	var deviceErr struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &deviceErr) == nil && deviceErr.Error != "" {
		return nil, &DeviceError{Code: deviceErr.Error, Message: deviceErr.Message}
	}

	return nil, parseHTTPError(status, body)
}

// GetUser validates the current token and returns the account it belongs to.
func (c *Client) GetUser() (*UserInfo, error) {
	resp, err := c.get("/cli/auth/user")
	if err != nil {
		return nil, err
	}

	var user UserInfo
	if err := json.Unmarshal(resp.Data, &user); err != nil {
		return nil, fmt.Errorf("failed to parse user: %w", err)
	}

	return &user, nil
}

// rawPost sends a JSON POST and returns status + body without mapping errors,
// because the device flow reports state through error responses.
func (c *Client) rawPost(path string, payload interface{}) (int, []byte, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}

	req, err := http.NewRequest("POST", c.BaseURL+path, bytes.NewReader(data))
	if err != nil {
		return 0, nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	c.applyAuthHeaders(req)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	return resp.StatusCode, body, nil
}
