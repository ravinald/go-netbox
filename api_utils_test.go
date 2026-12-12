package netbox

import (
	"os"
	"testing"
)

func HGetClient(t *testing.T) *APIClient {
	t.Helper()
	srv := os.Getenv("NETBOX_URL")
	token := os.Getenv("NETBOX_TOKEN")

	if srv == "" || token == "" {
		skipOrFail(t, "NETBOX_URL and NETBOX_TOKEN must be set")
	}
	return NewAPIClientFor(srv, token)
}

// skipOrFail lets a developer run the suite offline, while CI sets
// NETBOX_REQUIRE_LIVE so a missing NetBox fails the job instead of
// passing it with every live test skipped.
func skipOrFail(t *testing.T, reason string) {
	t.Helper()
	if os.Getenv("NETBOX_REQUIRE_LIVE") != "" {
		t.Fatal(reason)
	}
	t.Skip(reason)
}
