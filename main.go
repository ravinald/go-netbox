package netbox

import (
	"strings"
)

const authHeaderName = "Authorization"
const languageHeaderName = "Accept-Language"
const languageHeaderValue = "en-US"

func NewAPIClientFor(host string, token string) *APIClient {
	cfg := NewConfiguration()

	cfg.Servers[0].URL = host

	cfg.AddDefaultHeader(authHeaderName, AuthorizationHeader(token))

	cfg.AddDefaultHeader(
		languageHeaderName,
		languageHeaderValue,
	)

	return NewAPIClient(cfg)
}

// AuthorizationHeader returns the Authorization value NetBox expects for token:
// Bearer for a v2 token (nbt_<key>.<secret>), Token for a v1 token, which NetBox 4.6
// deprecates and 5.0 removes.
func AuthorizationHeader(token string) string {
	if strings.HasPrefix(token, "nbt_") {
		return "Bearer " + token
	}
	return "Token " + token
}
