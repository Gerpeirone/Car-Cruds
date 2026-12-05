package platform

import "net/http"

const AccountCookie = "__Host-carcruds-access"
const RefreshCookie = "__Secure-carcruds-refresh"

func PublicAccountRoute(r *http.Request) bool {
	switch r.Method + " " + r.URL.EscapedPath() {
	case "POST /v1/auth/register", "POST /v1/auth/login", "POST /v1/auth/refresh", "POST /v1/auth/logout":
		return true
	}
	return false
}
func AccountRoute(r *http.Request) bool {
	if PublicAccountRoute(r) {
		return true
	}
	switch r.Method + " " + r.URL.EscapedPath() {
	case "GET /v1/auth/me":
		return true
	}
	return false
}
