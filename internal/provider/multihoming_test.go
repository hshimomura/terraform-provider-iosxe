package provider

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/netascode/xmldot"
)

func TestMultihomingAttributesSchema(t *testing.T) {
	cases := []struct {
		name         string
		makeResource func() resource.Resource
		attributes   []string
	}{
		{"evpn", NewEVPNResource, []string{"multihoming_device_id"}},
		{"port_channel", NewInterfacePortChannelResource, []string{"evpn_ethernet_segment_auto_lacp"}},
		{"ethernet", NewInterfaceEthernetResource, []string{"evpn_multihoming_core_tracking"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			response := resource.SchemaResponse{}
			c.makeResource().Schema(context.Background(), resource.SchemaRequest{}, &response)
			for _, name := range c.attributes {
				attribute, ok := response.Schema.Attributes[name]
				if !ok || !attribute.IsOptional() {
					t.Errorf("missing optional native multihoming attribute %s", name)
				}
			}
		})
	}
}

func TestMultihomingNativePathsAndScopedRemoval(t *testing.T) {
	ctx := context.Background()
	evpn := EVPN{MultihomingDeviceId: types.StringValue("0200.0023.2400")}
	body := evpn.toBodyXML(ctx, evpn)
	if !strings.Contains(body, "<multihoming><device-id><id>0200.0023.2400</id>") || strings.Contains(body, "anycast-gateway") {
		t.Fatalf("LACP identity must use its own native leaf, preserving gateway MACs: %s", body)
	}
	var evpnRead EVPN
	evpnRead.fromBodyXML(ctx, xmldot.Get("<rpc-reply><data>"+body+"</data></rpc-reply>", "rpc-reply"))
	if evpnRead.MultihomingDeviceId.ValueString() != "0200.0023.2400" {
		t.Fatal("device ID did not round-trip")
	}
	port := InterfacePortChannel{Name: types.Int64Value(1), EvpnEthernetSegmentAutoLacp: types.BoolValue(true)}
	body = port.toBodyXML(ctx, port)
	if !strings.Contains(body, "<ethernet-segment-auto><ethernet-segment><auto><lacp>") {
		t.Fatalf("automatic Type-1 ESI must use the current Port-channel native model: %s", body)
	}
	portRead := InterfacePortChannel{Name: types.Int64Value(1)}
	portRead.fromBodyXML(ctx, xmldot.Get("<rpc-reply><data>"+body+"</data></rpc-reply>", "rpc-reply"))
	if !portRead.EvpnEthernetSegmentAutoLacp.ValueBool() {
		t.Fatal("automatic LACP settings did not round-trip")
	}
	core := InterfaceEthernet{Type: types.StringValue("TenGigabitEthernet"), Name: types.StringValue("1/1/1"), EvpnMultihomingCoreTracking: types.BoolValue(true)}
	body = core.toBodyXML(ctx, core)
	if !strings.Contains(body, "<multihoming><core-tracking>") || strings.Contains(body, "address") || strings.Contains(body, "isis") {
		t.Fatalf("tracking must not write underlay attributes: %s", body)
	}
	coreRead := InterfaceEthernet{Type: core.Type, Name: core.Name}
	coreRead.fromBodyXML(ctx, xmldot.Get("<rpc-reply><data>"+body+"</data></rpc-reply>", "rpc-reply"))
	if !coreRead.EvpnMultihomingCoreTracking.ValueBool() {
		t.Fatal("core tracking did not round-trip")
	}
	removed := core.addDeletePathsXML(ctx, "")
	if strings.Count(removed, `operation="remove"`) != 1 || !strings.Contains(removed, `core-tracking operation="remove"`) || strings.Contains(removed, `TenGigabitEthernet operation="remove"`) {
		t.Fatalf("destroy must only remove the owned tracking leaf: %s", removed)
	}
}
