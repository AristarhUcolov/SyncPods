//go:build windows

package win

import (
	"errors"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
)

// Windows makes a device node for every service a paired device lists in
// its SDP record. AirPods and Beats list the AAP service, and the node ID
// carries the Device ID record (vendor and product) and the address:
//
//	BTHENUM\{74EC2172-0BAD-4D01-8F77-997B2BE0722A}_VID&0001004C_PID&201B\7&1A2B3C4D&0&A1B2C3D4E5F6_C00000000
//
// The SyncPods driver (driver/windows) is installed on these nodes.
const aapServiceNode = `BTHENUM\{74EC2172-0BAD-4D01-8F77-997B2BE0722A}`

// aapNode is the AAP service node of one paired device.
type aapNode struct {
	Address   string // AA:BB:CC:DD:EE:FF
	VendorSrc uint16 // 1: Bluetooth SIG company ID, 2: USB vendor ID, 0: no Device ID record
	Vendor    uint16
	ProductID uint16
	Present   bool   // the node exists right now
	Service   string // the driver serving the node, "" for none
	Problem   uint32 // Device Manager's problem code, 0 when fine
}

// appleProduct returns the product ID if the Device ID record names Apple.
func (n aapNode) appleProduct() uint16 {
	if n.VendorSrc == 1 && n.Vendor == 0x004C {
		return n.ProductID
	}
	return 0
}

// parseAAPNodeID reads the address and the Device ID record from the ID of
// an AAP service node.
func parseAAPNodeID(id string) (aapNode, bool) {
	parts := strings.Split(strings.ToUpper(id), `\`)
	if len(parts) != 3 {
		return aapNode{}, false
	}
	rest, ok := strings.CutPrefix(parts[0]+`\`+parts[1], aapServiceNode)
	if !ok || (rest != "" && rest[0] != '_') {
		return aapNode{}, false
	}
	var n aapNode
	// _VID&ssssvvvv_PID&pppp
	if _, ids, ok := strings.Cut(rest, "_VID&"); ok {
		vid, pid, ok := strings.Cut(ids, "_PID&")
		if ok && len(vid) == 8 && len(pid) >= 4 {
			src, err1 := strconv.ParseUint(vid[:4], 16, 16)
			vendor, err2 := strconv.ParseUint(vid[4:], 16, 16)
			product, err3 := strconv.ParseUint(pid[:4], 16, 16)
			if err1 == nil && err2 == nil && err3 == nil {
				n.VendorSrc, n.Vendor, n.ProductID = uint16(src), uint16(vendor), uint16(product)
			}
		}
	}
	// 7&1A2B3C4D&0&A1B2C3D4E5F6_C00000000
	inst := parts[2]
	if i := strings.LastIndexByte(inst, '&'); i >= 0 {
		inst = inst[i+1:]
	}
	hex, _, _ := strings.Cut(inst, "_")
	if len(hex) != 12 {
		return aapNode{}, false
	}
	a, err := strconv.ParseUint(hex, 16, 48)
	if err != nil {
		return aapNode{}, false
	}
	n.Address = formatAddress(a)
	return n, true
}

// aapNodes lists the AAP service nodes Windows knows, present or not.
func aapNodes() []aapNode {
	devs, err := windows.SetupDiGetClassDevsEx(nil, "BTHENUM", 0, windows.DIGCF_ALLCLASSES, 0, "")
	if err != nil {
		return nil
	}
	defer devs.Close()
	var out []aapNode
	for i := 0; ; i++ {
		data, err := devs.EnumDeviceInfo(i)
		if errors.Is(err, windows.ERROR_NO_MORE_ITEMS) {
			break
		}
		if err != nil {
			continue
		}
		id, err := devs.DeviceInstanceID(data)
		if err != nil {
			continue
		}
		n, ok := parseAAPNodeID(id)
		if !ok {
			continue
		}
		var status, problem uint32
		if windows.CM_Get_DevNode_Status(&status, &problem, data.DevInst, 0) == nil {
			n.Present = true
			if status&windows.DN_HAS_PROBLEM != 0 {
				n.Problem = problem
			}
		}
		if v, err := devs.DeviceRegistryProperty(data, windows.SPDRP_SERVICE); err == nil {
			n.Service, _ = v.(string)
		}
		out = append(out, n)
	}
	return out
}
