package collector

import "testing"

func TestParseVmidFromVolid(t *testing.T) {
	cases := map[string]string{
		"local:backup/vzdump-qemu-100-2026_12_30-02_00_00.vma.zst": "100",
		"nfs:backup/vzdump-lxc-200-2026_12_30-02_00_00.tar.zst":    "200",
		"local:backup/vzdump-qemu-10123-2026_01_01-00_00_00.vma":   "10123",
		"local:iso/debian.iso": "",
		"":                     "",
	}
	for volid, want := range cases {
		if got := parseVmidFromVolid(volid); got != want {
			t.Fatalf("parseVmidFromVolid(%q) = %q, want %q", volid, got, want)
		}
	}
}

func TestBackupKindFromFormat(t *testing.T) {
	if got := backupKindFromFormat("tar.zst"); got != "lxc" {
		t.Fatalf("tar should map to lxc, got %q", got)
	}
	if got := backupKindFromFormat("vma.zst"); got != "qemu" {
		t.Fatalf("vma should map to qemu, got %q", got)
	}
	if got := backupKindFromFormat("pbs"); got != "qemu" {
		t.Fatalf("pbs should default to qemu, got %q", got)
	}
}
