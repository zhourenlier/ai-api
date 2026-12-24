package unit

import (
	"testing"

	sharedmodel "project.com/model"
)

func TestSharedModelIntStatusCatalog(t *testing.T) {
	if !sharedmodel.IsValidAdminStatus(sharedmodel.AdminStatusDisabled) ||
		!sharedmodel.IsValidAdminStatus(sharedmodel.AdminStatusEnabled) ||
		sharedmodel.IsValidAdminStatus(sharedmodel.AdminStatusDeleted) ||
		sharedmodel.IsValidAdminStatus(99) {
		t.Fatal("unexpected IsValidAdminStatus matrix")
	}
	if sharedmodel.AdminStatusName(sharedmodel.AdminStatusEnabled) != "enabled" ||
		sharedmodel.AdminStatusLabel(sharedmodel.AdminStatusDeleted) != "已删除" {
		t.Fatal("unexpected AdminStatus name/label")
	}

	if !sharedmodel.IsValidUserStatus(sharedmodel.UserStatusDisabled) ||
		!sharedmodel.IsValidUserStatus(sharedmodel.UserStatusEnabled) ||
		!sharedmodel.IsValidUserStatus(sharedmodel.UserStatusCancelled) ||
		sharedmodel.IsValidUserStatus(99) ||
		sharedmodel.IsValidUserManageStatus(sharedmodel.UserStatusCancelled) {
		t.Fatal("unexpected IsValidUserStatus matrix")
	}

	if !sharedmodel.IsValidMaintenanceStatus(sharedmodel.MaintenanceStatusDisabled) ||
		!sharedmodel.IsValidMaintenanceStatus(sharedmodel.MaintenanceStatusEnabled) ||
		sharedmodel.IsValidMaintenanceStatus(2) {
		t.Fatal("unexpected IsValidMaintenanceStatus matrix")
	}

	for _, status := range []int{
		sharedmodel.ProductStatusDisabled,
		sharedmodel.ProductStatusPending,
		sharedmodel.ProductStatusProvisioning,
		sharedmodel.ProductStatusReady,
		sharedmodel.ProductStatusFailed,
	} {
		if !sharedmodel.IsValidProductStatus(status) {
			t.Fatalf("expected valid product status %d", status)
		}
	}
	if sharedmodel.IsValidProductStatus(9) ||
		!sharedmodel.IsValidProductUpdateStatus(sharedmodel.ProductStatusReady) ||
		!sharedmodel.IsValidProductUpdateStatus(sharedmodel.ProductStatusDisabled) ||
		sharedmodel.IsValidProductUpdateStatus(sharedmodel.ProductStatusPending) {
		t.Fatal("unexpected ProductStatus validation matrix")
	}

	if !sharedmodel.IsValidOutboxStatus(sharedmodel.OutboxStatusPending) ||
		!sharedmodel.IsValidOutboxStatus(sharedmodel.OutboxStatusSent) ||
		!sharedmodel.IsValidOutboxStatus(sharedmodel.OutboxStatusDead) ||
		sharedmodel.IsValidOutboxStatus(0) {
		t.Fatal("unexpected OutboxStatus validation matrix")
	}

	if !sharedmodel.IsValidSourceEventType(sharedmodel.SourceEventOnline) ||
		sharedmodel.IsValidSourceEventType(0) ||
		sharedmodel.SourceEventTypeName(sharedmodel.SourceEventOnline) != "online" ||
		sharedmodel.SourceEventTypeLabel(sharedmodel.SourceEventBuy) != "购买支付" {
		t.Fatal("unexpected SourceEventType validation/mapping")
	}

	if !sharedmodel.IsValidDeviceOs(sharedmodel.DeviceOsIOS) ||
		sharedmodel.IsValidDeviceOs(99) ||
		sharedmodel.NormalizeDeviceOs(99) != sharedmodel.DeviceOsUnknown ||
		sharedmodel.ParseDeviceOs("HarmonyOS") != sharedmodel.DeviceOsHarmony ||
		sharedmodel.DeviceOsName(sharedmodel.DeviceOsWindows) != "windows" ||
		sharedmodel.DeviceOsLabel(sharedmodel.DeviceOsMacOS) != "macOS" {
		t.Fatal("unexpected DeviceOs validation/mapping")
	}
}
