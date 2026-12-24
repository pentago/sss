package model

import "testing"

// sss: upstream 67642b5c — the page to return to survives the OAuth2 round trip.
func TestWebSessionOAuth2RedirectURL(t *testing.T) {
	session := &WebSession{}
	if session.OAuth2RedirectURL() != "" {
		t.Error("OAuth2RedirectURL() must be empty by default")
	}
	session.StartOAuth2Flow("state", "verifier", "/unread")
	if got := session.OAuth2RedirectURL(); got != "/unread" {
		t.Errorf("OAuth2RedirectURL() = %q", got)
	}
	session.ClearOAuth2Flow()
	if session.OAuth2RedirectURL() != "" {
		t.Error("OAuth2RedirectURL() must be empty after Clear")
	}
}
