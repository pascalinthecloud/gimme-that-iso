package latest

import "testing"

func TestFind(t *testing.T) {
	tests := []struct {
		name, pattern string
		names         []string
		want          string
	}{
		{
			"ignores other flavours", "debian-*-amd64-netinst.iso",
			[]string{"debian-13.2.0-amd64-netinst.iso", "debian-edu-13.9.0-amd64-netinst.iso", "debian-mac-13.9.0-amd64-netinst.iso"},
			"debian-13.2.0-amd64-netinst.iso",
		},
		{
			"compares numerically", "debian-*-amd64-netinst.iso",
			[]string{"debian-13.10.0-amd64-netinst.iso", "debian-13.9.0-amd64-netinst.iso"},
			"debian-13.10.0-amd64-netinst.iso",
		},
		{
			"prefers the longer version", "ubuntu-*-desktop-amd64.iso",
			[]string{"ubuntu-24.04.5-desktop-amd64.iso", "ubuntu-24.04.5.1-desktop-amd64.iso", "ubuntu-24.04.4-desktop-amd64.iso"},
			"ubuntu-24.04.5.1-desktop-amd64.iso",
		},
		{
			"skips prereleases", "proxmox-ve_*.iso",
			[]string{"proxmox-ve_9.1-1.iso", "proxmox-ve_10.0-BETA-1.iso", "proxmox-ve_9.0-2.iso"},
			"proxmox-ve_9.1-1.iso",
		},
		{
			"skips other architectures and keeps the major version", "proxmox-ve_9.*.iso",
			[]string{"proxmox-ve_9.2-1.iso", "proxmox-ve_9.3-1.iso", "proxmox-ve_9.4-1-arm64.iso", "proxmox-ve_10.0-1.iso"},
			"proxmox-ve_9.3-1.iso",
		},
		{
			"supports dates", "archlinux-*-x86_64.iso",
			[]string{"archlinux-2026.09.01-x86_64.iso", "archlinux-2026.12.01-x86_64.iso"},
			"archlinux-2026.12.01-x86_64.iso",
		},
		{
			"treats dots literally", "a.b-*.iso",
			[]string{"axb-2.iso", "a.b-1.iso"},
			"a.b-1.iso",
		},
		{"no match", "debian-*.iso", []string{"fedora-43.iso", "../debian-1.iso", "debian-1/2.iso"}, ""},
		{"no candidates", "debian-*.iso", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Find(tt.pattern, tt.names)
			if got != tt.want || (err != nil) != (tt.want == "") {
				t.Errorf("Find() = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}
