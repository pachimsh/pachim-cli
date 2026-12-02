package config

import "testing"

func TestLoadCredentialsFromEnvToken(t *testing.T) {
	t.Setenv(TokenEnvVar, " abc ")

	creds, err := LoadCredentials("does-not-exist")
	if err != nil || creds.Token != "abc" {
		t.Fatalf("expected env token, got %+v %v", creds, err)
	}
}
