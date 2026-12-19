//go:build windows

package win

import "testing"

func TestParseAAPNodeID(t *testing.T) {
	tests := []struct {
		id   string
		ok   bool
		want aapNode
	}{
		{
			id:   `BTHENUM\{74EC2172-0BAD-4D01-8F77-997B2BE0722A}_VID&0001004C_PID&201B\7&1A2B3C4D&0&A1B2C3D4E5F6_C00000000`,
			ok:   true,
			want: aapNode{Address: "A1:B2:C3:D4:E5:F6", VendorSrc: 1, Vendor: 0x004C, ProductID: 0x201B},
		},
		{
			// Windows keeps the case it was given; the ID is case-insensitive.
			id:   `bthenum\{74ec2172-0bad-4d01-8f77-997b2be0722a}_vid&0001004c_pid&2014\7&1a2b3c4d&0&a1b2c3d4e5f6_c00000000`,
			ok:   true,
			want: aapNode{Address: "A1:B2:C3:D4:E5:F6", VendorSrc: 1, Vendor: 0x004C, ProductID: 0x2014},
		},
		{
			// No Device ID record: the address is still known.
			id:   `BTHENUM\{74EC2172-0BAD-4D01-8F77-997B2BE0722A}_LOCALMFG&0002\7&1A2B3C4D&0&A1B2C3D4E5F6_C00000000`,
			ok:   true,
			want: aapNode{Address: "A1:B2:C3:D4:E5:F6"},
		},
		{
			id:   `BTHENUM\{74EC2172-0BAD-4D01-8F77-997B2BE0722A}\7&1A2B3C4D&0&A1B2C3D4E5F6_C00000000`,
			ok:   true,
			want: aapNode{Address: "A1:B2:C3:D4:E5:F6"},
		},
		// Another service of the same headphones (Hands-Free).
		{id: `BTHENUM\{0000111E-0000-1000-8000-00805F9B34FB}_VID&0001004C_PID&201B\7&1A2B3C4D&0&A1B2C3D4E5F6_C00000000`},
		// A longer GUID that starts like the AAP one.
		{id: `BTHENUM\{74EC2172-0BAD-4D01-8F77-997B2BE0722A}X\7&1A2B3C4D&0&A1B2C3D4E5F6_C00000000`},
		// Not an address at the end.
		{id: `BTHENUM\{74EC2172-0BAD-4D01-8F77-997B2BE0722A}_VID&0001004C_PID&201B\7&1A2B3C4D&0&A1B2C3_C00000000`},
		{id: `BTHENUM\{74EC2172-0BAD-4D01-8F77-997B2BE0722A}_VID&0001004C_PID&201B\7&1A2B3C4D&0&A1B2C3D4E5FG_C00000000`},
		{id: `BTHENUM\{74EC2172-0BAD-4D01-8F77-997B2BE0722A}_VID&0001004C_PID&201B`},
		{id: ``},
	}
	for _, tc := range tests {
		got, ok := parseAAPNodeID(tc.id)
		if ok != tc.ok || got != tc.want {
			t.Errorf("parseAAPNodeID(%q) = %+v, %v; want %+v, %v", tc.id, got, ok, tc.want, tc.ok)
		}
	}
}

func TestAppleProduct(t *testing.T) {
	if p := (aapNode{VendorSrc: 1, Vendor: 0x004C, ProductID: 0x201B}).appleProduct(); p != 0x201B {
		t.Errorf("Apple record: %#04x", p)
	}
	// 0x004C read as a USB vendor ID is not Apple.
	if p := (aapNode{VendorSrc: 2, Vendor: 0x004C, ProductID: 0x201B}).appleProduct(); p != 0 {
		t.Errorf("USB record: %#04x", p)
	}
}

func TestAAPDriverState(t *testing.T) {
	const addr = "A1:B2:C3:D4:E5:F6"
	tests := []struct {
		name      string
		installed bool
		nodes     []aapNode
		ok        bool
		note      string
	}{
		{"not installed", false, nil, false, "windows"},
		{"installed, no AirPods paired", true, nil, true, ""},
		{"serving", true, []aapNode{{Address: addr, Present: true, Service: "SyncPodsAAP"}}, true, ""},
		{"test build outside test mode", true, []aapNode{{Address: addr, Present: true, Service: "SyncPodsAAP", Problem: 52}}, false, "windows-unsigned"},
		{"driver failed", true, []aapNode{{Address: addr, Present: true, Service: "syncpodsaap", Problem: 10}}, false, "windows-driver"},
		// Another program's driver on these nodes is not ours to report.
		{"other driver", true, []aapNode{{Address: addr, Present: true, Service: "MagicAAP", Problem: 10}}, true, ""},
		// Only nodes that exist right now count.
		{"absent node", true, []aapNode{{Address: addr, Service: "SyncPodsAAP", Problem: 52}}, true, ""},
	}
	for _, tc := range tests {
		ok, note := aapDriverState(tc.installed, tc.nodes)
		if ok != tc.ok || note != tc.note {
			t.Errorf("%s: %v, %q; want %v, %q", tc.name, ok, note, tc.ok, tc.note)
		}
	}
}
