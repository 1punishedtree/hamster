package services

import (
	"testing"

	"github.com/15b883/hamster/internal/dsm"
)

func TestFillStorageUsesVolumeUsageAndKeepsPoolCapacities(t *testing.T) {
	view := DashboardView{}
	info := dsm.StorageInfo{
		StoragePools: []dsm.StoragePool{
			{ID: "1", Desc: "池 A", Size: &dsm.StorageSize{Total: "1000", Used: "400"}},
			{ID: "2", Desc: "池 B", Size: &dsm.StorageSize{Total: "2000", Used: "800"}},
		},
		Volumes: []dsm.StorageVolume{
			{Size: &dsm.StorageSize{Total: "2500", Used: "900"}},
		},
	}

	fillStorage(&view, info)

	if view.StorageTotal != 3000 || view.StorageUsed != 900 {
		t.Fatalf("aggregate = %d/%d, want 900 used over 3000 pool capacity", view.StorageUsed, view.StorageTotal)
	}
	if len(view.StoragePools) != 2 {
		t.Fatalf("pool count = %d, want 2", len(view.StoragePools))
	}
	if view.StoragePools[0].Name != "池 A" || view.StoragePools[0].Total != 1000 {
		t.Errorf("first pool = %+v, want 池 A with 1000 total", view.StoragePools[0])
	}
	if view.StoragePools[1].Name != "池 B" || view.StoragePools[1].Total != 2000 {
		t.Errorf("second pool = %+v, want 池 B with 2000 total", view.StoragePools[1])
	}
}

func TestFillStorageFallsBackToVolumesWhenPoolSizesAreMissing(t *testing.T) {
	view := DashboardView{}
	info := dsm.StorageInfo{
		StoragePools: []dsm.StoragePool{{ID: "1", Desc: "池 A"}},
		Volumes: []dsm.StorageVolume{
			{Size: &dsm.StorageSize{Total: "5000", Used: "3500"}},
		},
	}

	fillStorage(&view, info)

	if view.StorageTotal != 5000 || view.StorageUsed != 3500 {
		t.Fatalf("aggregate = %d/%d, want 3500/5000 used/total", view.StorageUsed, view.StorageTotal)
	}
}
