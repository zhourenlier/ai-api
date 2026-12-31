package unit_test

import (
	"reflect"
	"testing"

	"project.com/services/admin/model"
)

func TestAdminPrincipalProductScopeRules(t *testing.T) {
	allScope := model.Principal{
		AdminID:     1,
		Username:    "root",
		AllProducts: true,
	}
	if !allScope.CanAccessProduct(1) || !allScope.CanAccessProduct(999) {
		t.Fatalf("AllProducts principal should access any product")
	}
	if ids := allScope.AllowedProductIDSlice(); ids != nil {
		t.Fatalf("AllProducts principal AllowedProductIDSlice expected nil, got %v", ids)
	}

	restricted := model.Principal{
		AdminID:     2,
		Username:    "ops",
		AllProducts: false,
		AllowedProductIDs: map[int]struct{}{
			3: {},
			1: {},
		},
	}
	if !restricted.CanAccessProduct(1) || !restricted.CanAccessProduct(3) {
		t.Fatalf("restricted principal should access granted products")
	}
	if restricted.CanAccessProduct(2) || restricted.CanAccessProduct(0) {
		t.Fatalf("restricted principal should be denied non-granted or invalid products")
	}
	if got := restricted.AllowedProductIDSlice(); !reflect.DeepEqual(got, []int{1, 3}) {
		t.Fatalf("expected sorted allowed IDs [1 3], got %v", got)
	}

	emptyScope := model.Principal{
		AdminID:     3,
		Username:    "auditor",
		AllProducts: false,
	}
	if emptyScope.CanAccessProduct(1) {
		t.Fatalf("empty product scope should deny access to all products")
	}
	if got := emptyScope.AllowedProductIDSlice(); len(got) != 0 || got == nil {
		t.Fatalf("expected non-nil empty slice for restricted zero-product principal, got %#v", got)
	}
}
