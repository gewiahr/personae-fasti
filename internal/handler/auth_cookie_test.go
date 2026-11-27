package handler

import (
	"net/http"
	"testing"
	"time"
)

func TestRefreshCookieSecurity(t *testing.T) {
	cookie := refreshCookie("value", time.Now().Add(time.Hour))
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteNoneMode || cookie.Path != "/" || cookie.Domain != "" {
		t.Fatalf("insecure refresh cookie settings: %+v", cookie)
	}
}
