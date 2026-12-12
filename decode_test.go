package netbox

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func TestDecodeUnknownEnumValue(t *testing.T) {
	var it InterfaceType
	body := `{"value": "wifi-99", "label": "IEEE 802.11zz (Wi-Fi 99)"}`
	if err := json.Unmarshal([]byte(body), &it); err != nil {
		t.Fatalf("unknown enum value rejected: %v", err)
	}
	if got := string(it.GetValue()); got != "wifi-99" {
		t.Errorf("value = %q, want wifi-99", got)
	}
	if it.GetValue().IsValid() {
		t.Error("IsValid() = true for a value the schema does not list")
	}
}

func TestDecodeSparseResponses(t *testing.T) {
	cases := map[string]string{
		"fields=id,address": `{"id": 7, "address": "10.0.0.1/32"}`,
		"brief=true":        `{"id": 7, "url": "http://nb/api/ipam/ip-addresses/7/", "display": "10.0.0.1/32", "family": {"value": 4, "label": "IPv4"}, "address": "10.0.0.1/32", "description": ""}`,
		"omit=nat_outside":  `{"id": 7, "url": "", "display": "", "display_url": "", "family": {"value": 4, "label": "IPv4"}, "address": "10.0.0.1/32", "assigned_object": null, "created": null, "last_updated": null}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			var ip IPAddress
			if err := json.Unmarshal([]byte(body), &ip); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if ip.GetId() != 7 || ip.GetAddress() != "10.0.0.1/32" {
				t.Errorf("got id=%d address=%q", ip.GetId(), ip.GetAddress())
			}
		})
	}
}

func TestDecodeDeviceEmptyDescription(t *testing.T) {
	var d Device
	body := `{"id": 1, "url": "http://nb/api/dcim/devices/1/", "display": "sw1", "name": "sw1", "description": ""}`
	if err := json.Unmarshal([]byte(body), &d); err != nil {
		t.Fatalf("decode: %v", err)
	}
}

func TestVLANGroupVidRangesType(t *testing.T) {
	f, ok := reflect.TypeOf(VLANGroup{}).FieldByName("VidRanges")
	if !ok {
		t.Fatal("VLANGroup has no VidRanges field")
	}
	if want := reflect.TypeOf([][]int32{}); f.Type != want {
		t.Fatalf("VidRanges is %v, want %v", f.Type, want)
	}

	var g VLANGroup
	if err := json.Unmarshal([]byte(`{"id": 1, "vid_ranges": [[100, 199], [300, 300]]}`), &g); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !reflect.DeepEqual(g.VidRanges, [][]int32{{100, 199}, {300, 300}}) {
		t.Errorf("VidRanges = %v", g.VidRanges)
	}
}

func TestASNHolds32BitPrivateRange(t *testing.T) {
	var a ASN
	if err := json.Unmarshal([]byte(`{"id": 1, "asn": 4200000100}`), &a); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if a.GetAsn() != 4200000100 {
		t.Errorf("Asn = %d, want 4200000100", a.GetAsn())
	}
}

func TestPaginateFollowsIDCursor(t *testing.T) {
	ids := []int64{3, 4, 9, 10, 11, 20, 21}
	var starts []int64
	fetch := func(start int64, limit int32) ([]IPAddress, error) {
		starts = append(starts, start)
		var page []IPAddress
		for _, id := range ids {
			if id >= start && int32(len(page)) < limit {
				page = append(page, IPAddress{Id: id})
			}
		}
		return page, nil
	}

	got, err := Paginate(3, fetch)
	if err != nil {
		t.Fatal(err)
	}
	var gotIDs []int64
	for _, ip := range got {
		gotIDs = append(gotIDs, ip.GetId())
	}
	if !reflect.DeepEqual(gotIDs, ids) {
		t.Errorf("ids = %v, want %v", gotIDs, ids)
	}
	if want := []int64{0, 10, 21}; !reflect.DeepEqual(starts, want) {
		t.Errorf("starts = %v, want %v", starts, want)
	}
}

func TestPaginateStopsWithoutIDs(t *testing.T) {
	calls := 0
	fetch := func(start int64, limit int32) ([]IPAddress, error) {
		calls++
		if calls > 2 {
			return nil, fmt.Errorf("looped")
		}
		return []IPAddress{{}, {}}, nil
	}
	if _, err := Paginate(2, fetch); err == nil || calls != 2 {
		t.Fatalf("err = %v after %d calls; want a cursor error on call 2", err, calls)
	}
}
