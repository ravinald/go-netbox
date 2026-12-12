package netbox

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const sweepRoot = "testdata/sweep"

type sweepVariant struct {
	name   string
	method string
	arg    func(reflect.Type) reflect.Value
}

var sweepVariants = []sweepVariant{
	{name: "plain"},
	{name: "brief", method: "Brief", arg: func(reflect.Type) reflect.Value { return reflect.ValueOf(true) }},
	{name: "fields", method: "Fields", arg: func(t reflect.Type) reflect.Value {
		if t.Kind() == reflect.Slice {
			return reflect.ValueOf([]string{"id", "display"})
		}
		return reflect.ValueOf("id,display")
	}},
}

type sweepCall struct {
	name    string
	variant string
	execute func() (*http.Response, error)
}

func (c sweepCall) run(t *testing.T) (*http.Response, error) {
	t.Helper()
	res, err := c.execute()
	if res == nil && err != nil && strings.HasSuffix(err.Error(), "is required and must be specified") {
		t.Skipf("takes a required filter the sweep cannot supply: %v", err)
	}
	return res, err
}

type sweepRecord struct {
	File   string `json:"file"`
	Status int    `json:"status"`
}

// sweepCalls finds every list operation by reflection, so an endpoint a NetBox release
// adds is covered as soon as the generator emits it.
func sweepCalls(t *testing.T, client *APIClient) []sweepCall {
	t.Helper()
	ctx := context.Background()
	var calls []sweepCall
	services := reflect.ValueOf(client).Elem()
	for i := 0; i < services.NumField(); i++ {
		field := services.Type().Field(i)
		service := services.Field(i)
		if service.Kind() == reflect.Interface {
			service = service.Elem()
		}
		if !field.IsExported() || !strings.HasSuffix(field.Name, "API") || service.Kind() != reflect.Ptr {
			continue
		}
		for j := 0; j < service.NumMethod(); j++ {
			method := service.Type().Method(j)
			if !strings.HasSuffix(method.Name, "List") || method.Type.NumIn() != 2 || method.Type.NumOut() != 1 {
				continue
			}
			for _, v := range sweepVariants {
				request := service.Method(j).Call([]reflect.Value{reflect.ValueOf(ctx)})[0]
				if limit := request.MethodByName("Limit"); limit.IsValid() {
					request = limit.Call([]reflect.Value{reflect.ValueOf(int32(2))})[0]
				}
				if v.method != "" {
					set := request.MethodByName(v.method)
					if !set.IsValid() {
						continue
					}
					request = set.Call([]reflect.Value{v.arg(set.Type().In(0))})[0]
				}
				execute := request.MethodByName("Execute")
				calls = append(calls, sweepCall{
					name:    field.Name + "." + method.Name,
					variant: v.name,
					execute: func() (*http.Response, error) {
						out := execute.Call(nil)
						res, _ := out[1].Interface().(*http.Response)
						err, _ := out[2].Interface().(error)
						return res, err
					},
				})
			}
		}
	}
	if len(calls) == 0 {
		t.Fatal("found no list operations on APIClient")
	}
	return calls
}

func sweepKey(u *url.URL) string {
	return u.Path + "?" + u.Query().Encode()
}

// TestListSweep decodes every list operation plain, brief and with fields= against a
// NetBox loaded with netbox-demo-data. With no NetBox it replays the responses recorded
// for the version in api/netbox_version, so every pull request checks decoding offline.
func TestListSweep(t *testing.T) {
	if os.Getenv("NETBOX_URL") == "" && os.Getenv("NETBOX_REQUIRE_LIVE") == "" {
		sweepReplay(t)
		return
	}
	client := HGetClient(t)
	record := os.Getenv("NETBOX_RECORD") != ""
	var dir string
	index := map[string]sweepRecord{}
	if record {
		dir = filepath.Join(sweepRoot, sweepVersion(t))
		if err := os.RemoveAll(sweepRoot); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range sweepCalls(t, client) {
		t.Run(c.name+"/"+c.variant, func(t *testing.T) {
			res, err := c.run(t)
			if res == nil {
				t.Fatalf("no response: %v", err)
			}
			if record {
				body, readErr := io.ReadAll(res.Body)
				if readErr != nil {
					t.Fatal(readErr)
				}
				file := c.name + "." + c.variant + ".json"
				if writeErr := os.WriteFile(filepath.Join(dir, file), body, 0o644); writeErr != nil {
					t.Fatal(writeErr)
				}
				index[sweepKey(res.Request.URL)] = sweepRecord{File: file, Status: res.StatusCode}
			}
			if err != nil {
				t.Fatalf("HTTP %d: %v", res.StatusCode, err)
			}
		})
	}
	if record {
		body, err := json.MarshalIndent(index, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "index.json"), append(body, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func sweepVersion(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("api/netbox_version")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

func sweepReplay(t *testing.T) {
	dir := filepath.Join(sweepRoot, sweepVersion(t))
	raw, err := os.ReadFile(filepath.Join(dir, "index.json"))
	if err != nil {
		t.Skipf("no recorded responses for this version: %v", err)
	}
	index := map[string]sweepRecord{}
	if err := json.Unmarshal(raw, &index); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec, ok := index[sweepKey(r.URL)]
		if !ok {
			http.NotFound(w, r)
			return
		}
		body, err := os.ReadFile(filepath.Join(dir, rec.File))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(rec.Status)
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	missing := 0
	for _, c := range sweepCalls(t, NewAPIClientFor(srv.URL, "nbt_replay000000.replay")) {
		t.Run(c.name+"/"+c.variant, func(t *testing.T) {
			res, err := c.run(t)
			if res != nil && res.StatusCode == http.StatusNotFound && res.Header.Get("Content-Type") != "application/json" {
				missing++
				t.Skip("not recorded")
			}
			if err != nil {
				t.Fatal(err)
			}
		})
	}
	if missing > 0 {
		t.Logf("%d calls have no recorded response; refresh them with make record", missing)
	}
}
