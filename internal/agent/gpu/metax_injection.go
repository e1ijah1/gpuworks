package gpu

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strconv"

	"gpuworks.ai/gpuworks/internal/accelerator"
	agentruntime "gpuworks.ai/gpuworks/internal/agent/runtime"
	"gpuworks.ai/gpuworks/internal/proto"
)

// metaxControlDevice is the node the MACA runtime opens before it touches a
// card. Measured on an eight-card MXC550 host on 2026-12-12: a container
// given this node and one card's DRM render node sees exactly that card
// (torch reports one device carrying the card's UUID) and cannot open any
// other card's node.
const metaxControlDevice = "/dev/mxcd"

// metaxVisibleDevices is the environment key the MACA runtime reads to pick
// the cards a container gets. The vendor definition declares it as a card
// selection key (ADR 0129 decision 8); the image's cu-bridge reads
// CUDA_VISIBLE_DEVICES for the same cards, so the grant writes both.
const metaxVisibleDevices = "MACA_VISIBLE_DEVICES"

var _ DriverAwareInjector = (*MetaXProber)(nil)

// RuntimeInjection has no runtime to ask for: a caller that does not say
// which container runtime will start the workload gets nothing granted, the
// same as Kunlun and Iluvatar. gpu.ResolveInjection reaches
// RuntimeInjectionForDriver instead.
func (p *MetaXProber) RuntimeInjection(indexes []int) RuntimeInjection {
	return p.RuntimeInjectionForDriver(indexes, agentruntime.Target{})
}

// RuntimeInjectionForDriver implements DriverAwareInjector. Docker passes
// only the granted nodes, so MACA numbers the one granted card 0 inside the
// container; a runtime that sees the host's whole /dev keeps the host's own
// number.
//
// One card is granted: the container device view was verified for a single
// card only. The card must still be the one the probe saw at that index, its
// render node must be the character device sysfs names for it, and the
// control node must exist. Any shortfall refuses the whole grant, with no
// partial devices, environment or mounts.
func (p *MetaXProber) RuntimeInjectionForDriver(indexes []int, target agentruntime.Target) RuntimeInjection {
	if len(indexes) == 0 {
		return RuntimeInjection{}
	}
	fail := func(code, reason string) RuntimeInjection {
		return rejectedInjection(proto.RuntimeFailure{Code: code, Vendor: p.Vendor()}, reason)
	}
	actual := accelerator.HostRuntime{OS: runtime.GOOS, Arch: runtime.GOARCH, Driver: target.Name}
	if err := RuntimeRequirementError(p.Vendor(), actual); err != nil {
		return rejectedInjection(err.Failure, err.Error())
	}
	if len(indexes) != 1 || indexes[0] < 0 {
		return fail(proto.ErrorAcceleratorDeviceUnavailable, "MetaX grants one card at a time: the container device view is verified for a single card only")
	}
	index := indexes[0]
	out, err := p.exec(context.Background(), "-L")
	if err != nil {
		return fail(proto.ErrorAcceleratorInventoryUnavailable, "cannot verify MetaX device inventory: mx-smi: "+err.Error())
	}
	cards, valid := validatedMetaXList(out)
	if !valid || len(cards) == 0 {
		return fail(proto.ErrorAcceleratorInventoryUnavailable, "cannot verify MetaX device inventory: mx-smi listed no usable cards")
	}
	byIndex := make(map[int]proto.GPUInfo, len(cards))
	for _, card := range cards {
		byIndex[card.Index] = card
	}
	card, ok := byIndex[index]
	if !ok {
		return fail(proto.ErrorAcceleratorDeviceUnavailable, fmt.Sprintf("MetaX device %d is absent from the mx-smi inventory", index))
	}
	// A missing baseline means no successful probe has recorded this index yet
	// (a grant before the first successful probe); the live inventory and
	// device checks below are then the only identity check, as for Iluvatar.
	// Once a probe has recorded the index, the launch must still see that
	// card's UUID and PCI address.
	if expected, had := p.seen.at(index); had && (expected.UUID != card.UUID || accelerator.NormalizeBDF(expected.PCIeBDF) != accelerator.NormalizeBDF(card.PCIeBDF)) {
		return fail(proto.ErrorAcceleratorDeviceUnavailable, fmt.Sprintf("MetaX index %d changed from %s at %s to %s at %s since probe", index, expected.UUID, expected.PCIeBDF, card.UUID, card.PCIeBDF))
	}
	if !accelerator.CardHealthy(card.Ownership, card.HealthStatus) {
		return fail(proto.ErrorAcceleratorDeviceUnavailable, fmt.Sprintf("MetaX device %d is not available: %s", index, card.HealthStatus))
	}
	render, selectedNodes, err := p.metaxCardNodes(card.PCIeBDF)
	if err != nil {
		return fail(proto.ErrorAcceleratorDeviceUnavailable, "cannot verify MetaX device nodes of "+card.PCIeBDF+": "+err.Error())
	}
	managed := make([]string, 0, 1+len(selectedNodes)+2*len(cards))
	managed = append(managed, metaxControlDevice)
	for _, listed := range cards {
		if listed.Index == index {
			managed = append(managed, selectedNodes...)
			continue
		}
		// Another card's device nodes are replaced among the workload's
		// mappings too, but collecting them is best effort: an unselected
		// bad card must not block the selected healthy card's grant.
		managed = append(managed, p.metaxCardDRMNodes(listed.PCIeBDF)...)
	}
	if err := p.requireCharDevice(metaxControlDevice); err != nil {
		return fail(proto.ErrorAcceleratorDeviceUnavailable, "required MetaX control device is unavailable: "+metaxControlDevice+": "+err.Error())
	}
	visible := strconv.Itoa(index)
	if target.View == agentruntime.ViewGranted {
		visible = "0"
	}
	return RuntimeInjection{
		ClearEnv: []string{metaxVisibleDevices, accelerator.EnvCUDAVisibleDevices},
		Env: map[string]string{
			metaxVisibleDevices:               visible,
			accelerator.EnvCUDAVisibleDevices: visible,
		},
		Grant: agentruntime.DeviceGrant{
			// The plain runtime, so that a node whose default runtime injects
			// another vendor's devices cannot add them.
			RuntimeClass: agentruntime.PlainRuntimeClass,
			Devices: []agentruntime.Device{
				{Path: metaxControlDevice, Access: agentruntime.DeviceAccessAll},
				{Path: render, Access: agentruntime.DeviceAccessAll},
			},
			Replaces: agentruntime.Replaced{Devices: managed},
		},
	}
}

// requireCharDevice checks that path is a character device on the host.
func (p *MetaXProber) requireCharDevice(path string) error {
	info, err := p.inspect(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeCharDevice == 0 {
		return fmt.Errorf("not a character device")
	}
	return nil
}
