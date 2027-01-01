package main

import (
	"slices"
	"strings"
	"testing"
)

func TestMounts(t *testing.T) {
	st := func(string) (uint64, uint64) { return 1 << 30, 2 << 30 }
	d := parseMounts("/dev/sda2 / ext4 rw 0 0\n/dev/sda1 /boot/efi vfat rw 0 0\n/dev/loop3 /snap/x squashfs ro 0 0\ntmpfs /tmp tmpfs rw 0 0\n/dev/sdb1 /media/f/Mes\\040Jeux ntfs3 rw 0 0\n/dev/sda2 /home btrfs rw 0 0\n", st)
	if len(d) != 2 || d[0].Name != "Système" || d[1].Name != "Mes Jeux" {
		t.Fatal(d)
	}
	// Bazzite : racine composefs, un seul disque vu à plusieurs endroits.
	d = parseMounts("composefs / overlay ro 0 0\n/dev/nvme0n1p3 /etc btrfs rw 0 0\n/dev/nvme0n1p3 /sysroot btrfs ro 0 0\n/dev/nvme0n1p3 /var btrfs rw 0 0\n/dev/nvme0n1p3 /var/home btrfs rw 0 0\n/dev/nvme0n1p2 /boot ext4 rw 0 0\n/dev/sda1 /run/media/f/Jeux ext4 rw 0 0\n/dev/sdb1 /var/mnt/data ext4 rw 0 0\n", st)
	if len(d) != 3 || d[0].Name != "Système" || d[1].Name != "Jeux" || d[2].Name != "data" {
		t.Fatal(d)
	}
}

func TestKeyboard(t *testing.T) {
	for _, c := range []struct {
		k, lay string
		code   int
	}{{"a", "fr", 16}, {"z", "fr", 17}, {"q", "fr", 30}, {"w", "fr", 44}, {"m", "fr", 39}, {"c", "fr", 46}, {"v", "fr", 47}, {"s", "fr", 31},
		{"a", "us", 30}, {"z", "us", 44}, {"z", "de", 21}, {"ctrl", "fr", 29}, {"f5", "fr", 63}, {"1", "fr", 2}} {
		if g, err := evdev(c.k, c.lay); err != nil || g != c.code {
			t.Error(c, g, err)
		}
	}
	if l := kxkb("[Layout]\nDisplayNames=\nLayoutList=fr,us\nUse=true\n"); !slices.Equal(l, []string{"fr", "us"}) {
		t.Error(l)
	}
	if kxkb("[Layout]\nLayoutList=fr\nUse=false\n") != nil {
		t.Error("disposition désactivée")
	}
	if n := len(keyEvent(30, 1)); n != 48 {
		t.Error(n)
	}
	if !strings.Contains(unit("/home/a b/x%y"), `ExecStart="/home/a b/x%%y" -quiet`) {
		t.Error("unité systemd")
	}
	for _, k := range defaultDeck().Pages[0].Keys {
		if k.Action.Type == "keys" {
			ks, _ := parseCombo(k.Action.Value)
			for _, x := range ks {
				if _, err := evdev(x, "fr"); err != nil {
					t.Error(k.Label, err)
				}
			}
		}
	}
}
