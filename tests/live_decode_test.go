package main

import (
	"context"
	"fmt"
	"math/rand"
	"net/http"
	"testing"

	"github.com/ravinald/go-netbox/v4"
)

type cleanupFunc func(t *testing.T, client *netbox.APIClient)

func (f cleanupFunc) Cleanup(t *testing.T, client *netbox.APIClient) { f(t, client) }

func mustOK(t *testing.T, msg string, res *http.Response, err error) {
	t.Helper()
	if err != nil {
		fatalHttp(t, msg, err, res)
	}
}

// TestLiveDecode writes the objects nbsync manages through the client, then reads them
// back plain, brief, fields-limited and paginated by ID cursor. Every read must decode.
func TestLiveDecode(t *testing.T) {
	h := GetHarness(t)
	defer h.Cleanup(t)
	ctx := context.Background()
	c := h.client
	dev := h.defaults.Device

	iface, res, err := c.DcimAPI.DcimInterfacesCreate(ctx).WritableInterfaceRequest(*netbox.NewWritableInterfaceRequest(
		netbox.BriefCoolingIntakeRequestDevice{Int64: &dev.Id}, "eth0", netbox.BULKINTERFACEREQUESTTYPE__1000BASE_T,
	)).Execute()
	mustOK(t, "create interface", res, err)

	base := fmt.Sprintf("10.%d.%d", rand.Intn(256), rand.Intn(256))
	prefixStr := base + ".0/24"
	prefix, res, err := c.IpamAPI.IpamPrefixesCreate(ctx).WritablePrefixRequest(*netbox.NewWritablePrefixRequest(prefixStr)).Execute()
	mustOK(t, "create prefix", res, err)
	h.AddCleanup(cleanupFunc(func(t *testing.T, c *netbox.APIClient) {
		c.IpamAPI.IpamPrefixesDestroy(context.Background(), prefix.Id).Execute()
	}))

	var ipIDs []int64
	for i := 1; i <= 5; i++ {
		req := netbox.NewWritableIPAddressRequest(fmt.Sprintf("%s.%d/24", base, i))
		if i == 1 {
			req.SetAssignedObjectType("dcim.interface")
			req.SetAssignedObjectId(iface.Id)
		}
		ip, res, err := c.IpamAPI.IpamIpAddressesCreate(ctx).WritableIPAddressRequest(*req).Execute()
		mustOK(t, "create ip address", res, err)
		ipIDs = append(ipIDs, ip.Id)
	}
	h.AddCleanup(cleanupFunc(func(t *testing.T, c *netbox.APIClient) {
		for _, id := range ipIDs {
			c.IpamAPI.IpamIpAddressesDestroy(context.Background(), id).Execute()
		}
		c.DcimAPI.DcimInterfacesDestroy(context.Background(), iface.Id).Execute()
	}))

	ct, res, err := c.VirtualizationAPI.VirtualizationClusterTypesCreate(ctx).ClusterTypeRequest(*netbox.NewClusterTypeRequest("ct-"+randString(6), "ct-"+randString(6))).Execute()
	mustOK(t, "create cluster type", res, err)
	cl, res, err := c.VirtualizationAPI.VirtualizationClustersCreate(ctx).WritableClusterRequest(*netbox.NewWritableClusterRequest("cl-"+randString(6), netbox.BulkClusterRequestType{Int64: &ct.Id})).Execute()
	mustOK(t, "create cluster", res, err)
	vmReq := netbox.NewWritableVirtualMachineRequest("vm-" + randString(6))
	vmReq.SetCluster(netbox.BulkDeviceRequestCluster{Int64: &cl.Id})
	vm, res, err := c.VirtualizationAPI.VirtualizationVirtualMachinesCreate(ctx).WritableVirtualMachineRequest(*vmReq).Execute()
	mustOK(t, "create virtual machine", res, err)
	vmi, res, err := c.VirtualizationAPI.VirtualizationInterfacesCreate(ctx).WritableVMInterfaceRequest(*netbox.NewWritableVMInterfaceRequest(netbox.BulkVMInterfaceRequestVirtualMachine{Int64: &vm.Id}, "ens5")).Execute()
	mustOK(t, "create vm interface", res, err)
	h.AddCleanup(cleanupFunc(func(t *testing.T, c *netbox.APIClient) {
		bg := context.Background()
		c.VirtualizationAPI.VirtualizationInterfacesDestroy(bg, vmi.Id).Execute()
		c.VirtualizationAPI.VirtualizationVirtualMachinesDestroy(bg, vm.Id).Execute()
		c.VirtualizationAPI.VirtualizationClustersDestroy(bg, cl.Id).Execute()
		c.VirtualizationAPI.VirtualizationClusterTypesDestroy(bg, ct.Id).Execute()
	}))

	t.Run("plain", func(t *testing.T) {
		vms, res, err := c.VirtualizationAPI.VirtualizationVirtualMachinesList(ctx).Id([]int64{vm.Id}).Execute()
		mustOK(t, "list vms", res, err)
		if len(vms.Results) != 1 || vms.Results[0].GetCluster().Id != cl.Id {
			t.Errorf("vm list = %+v", vms.Results)
		}
		ifs, res, err := c.DcimAPI.DcimInterfacesList(ctx).DeviceId([]int64{dev.Id}).Execute()
		mustOK(t, "list interfaces", res, err)
		if len(ifs.Results) != 1 || ifs.Results[0].Type.GetValue() != netbox.BULKINTERFACEREQUESTTYPE__1000BASE_T {
			t.Errorf("interface list = %+v", ifs.Results)
		}
		_, res, err = c.VirtualizationAPI.VirtualizationInterfacesList(ctx).VirtualMachineId([]int64{vm.Id}).Execute()
		mustOK(t, "list vm interfaces", res, err)
		_, res, err = c.IpamAPI.IpamPrefixesList(ctx).Id([]int64{prefix.Id}).Execute()
		mustOK(t, "list prefixes", res, err)
		ip, res, err := c.IpamAPI.IpamIpAddressesRetrieve(ctx, ipIDs[0]).Execute()
		mustOK(t, "retrieve assigned ip", res, err)
		if ip.GetAssignedObjectId() != iface.Id {
			t.Errorf("assigned_object_id = %d, want %d", ip.GetAssignedObjectId(), iface.Id)
		}
	})

	t.Run("brief", func(t *testing.T) {
		_, res, err := c.IpamAPI.IpamIpAddressesList(ctx).Parent([]string{prefixStr}).Brief(true).Execute()
		mustOK(t, "brief ip list", res, err)
		_, res, err = c.DcimAPI.DcimInterfacesList(ctx).DeviceId([]int64{dev.Id}).Brief(true).Execute()
		mustOK(t, "brief interface list", res, err)
		_, res, err = c.VirtualizationAPI.VirtualizationVirtualMachinesList(ctx).Id([]int64{vm.Id}).Brief(true).Execute()
		mustOK(t, "brief vm list", res, err)
	})

	t.Run("fields", func(t *testing.T) {
		ips, res, err := c.IpamAPI.IpamIpAddressesList(ctx).Parent([]string{prefixStr}).Fields("id,address").Execute()
		mustOK(t, "fields ip list", res, err)
		if len(ips.Results) != 5 || ips.Results[0].GetAddress() == "" {
			t.Errorf("fields ip list = %+v", ips.Results)
		}
	})

	t.Run("paginate", func(t *testing.T) {
		got, err := netbox.Paginate(2, func(start int64, limit int32) ([]netbox.IPAddress, error) {
			page, res, err := c.IpamAPI.IpamIpAddressesList(ctx).Parent([]string{prefixStr}).Start(start).Limit(limit).Execute()
			if err != nil {
				return nil, fmt.Errorf("%w (HTTP %v)", err, res)
			}
			return page.Results, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(ipIDs) {
			t.Fatalf("paginated %d addresses, want %d", len(got), len(ipIDs))
		}
		for i, ip := range got {
			if ip.Id != ipIDs[i] {
				t.Errorf("result %d id = %d, want %d", i, ip.Id, ipIDs[i])
			}
		}
	})
}
