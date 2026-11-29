package services

import (
	"testing"

	"github.com/15b883/hamster/internal/dsm"
)

func TestStoragePoolForPathMapsRealPathToPool(t *testing.T) {
	info := dsm.StorageInfo{
		StoragePools: []dsm.StoragePool{
			{ID: "1", Desc: "影视盘"},
			{ID: "2", Desc: "资料存储"},
		},
		Volumes: []dsm.StorageVolume{
			{VolPath: "/volume1", PoolPath: "pool_1"},
			{VolPath: "/volume2", PoolPath: "pool_2"},
		},
	}

	for path, want := range map[string]string{
		"/volume1/Movies/Drama": "影视盘",
		"/volume2/Documents":    "资料存储",
		"/volume10/Other":       "",
		"relative/path":         "",
		"":                      "",
	} {
		t.Run(path, func(t *testing.T) {
			if got := storagePoolForPath(path, info); got != want {
				t.Errorf("storagePoolForPath(%q) = %q, want %q", path, got, want)
			}
		})
	}
}

func TestStoragePoolForPathUsesSinglePoolWhenPoolPathIsUnrecognized(t *testing.T) {
	info := dsm.StorageInfo{
		StoragePools: []dsm.StoragePool{{ID: "1", Desc: "唯一资源池"}},
		Volumes:      []dsm.StorageVolume{{VolPath: "/volume1", PoolPath: "unknown-format"}},
	}
	if got := storagePoolForPath("/volume1/shared", info); got != "唯一资源池" {
		t.Fatalf("storagePoolForPath() = %q, want 唯一资源池", got)
	}
}

func TestStoragePoolForPathDoesNotGuessBetweenUnmatchedPools(t *testing.T) {
	info := dsm.StorageInfo{
		StoragePools: []dsm.StoragePool{{ID: "1", Desc: "池一"}, {ID: "2", Desc: "池二"}},
		Volumes:      []dsm.StorageVolume{{VolPath: "/volume1", PoolPath: "unrecognized"}},
	}
	if got := storagePoolForPath("/volume1/shared", info); got != "" {
		t.Fatalf("storagePoolForPath() = %q, want empty for ambiguous mapping", got)
	}
}
