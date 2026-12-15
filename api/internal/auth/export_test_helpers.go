package auth

import (
	"net/http"
	"net/http/httptest"
)

// SessionForTest returns the session cookie a would give to subject. It is
// for the tests of other packages; it gives no access a caller with the
// session key does not already have.
func SessionForTest(a *Auth, subject string) *http.Cookie {
	w := httptest.NewRecorder()
	a.startSession(w, Identity{Subject: subject})
	return w.Result().Cookies()[0]
}
