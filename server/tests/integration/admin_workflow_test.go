//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

type apiEnvelope struct {
	Code string          `json:"code"`
	Data json.RawMessage `json:"data"`
}

type adminPrincipal struct {
	ID          int      `json:"id"`
	Permissions []string `json:"permissions"`
}

type createdResource struct {
	ID int `json:"id"`
}

// TestAdminBusinessWorkflow validates authentication, RBAC union, conflict mapping,
// root protection, session revocation, auditing, and logical deletion through HTTP.
func TestAdminBusinessWorkflow(t *testing.T) {
	requireIntegration(t)
	baseURL := strings.TrimRight(os.Getenv("ADMIN_BASE_URL"), "/")
	rootToken := login(t, baseURL, os.Getenv("ADMIN_USERNAME"), os.Getenv("ADMIN_PASSWORD"), http.StatusOK)
	root := decodeData[adminPrincipal](t, request(t, http.MethodGet, baseURL+"/admin/v1/auth/me", rootToken, nil, http.StatusOK))
	request(t, http.MethodDelete, fmt.Sprintf("%s/admin/v1/admins/%d", baseURL, root.ID), rootToken, nil, http.StatusForbidden)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	groupOne := createGroup(t, baseURL, rootToken, "integration-read-"+suffix, []string{"system.admin.read"})
	defer request(t, http.MethodDelete, fmt.Sprintf("%s/admin/v1/admin-groups/%d", baseURL, groupOne), rootToken, nil, http.StatusOK)
	groupTwo := createGroup(t, baseURL, rootToken, "integration-group-"+suffix, []string{"system.admin-group.read"})
	defer request(t, http.MethodDelete, fmt.Sprintf("%s/admin/v1/admin-groups/%d", baseURL, groupTwo), rootToken, nil, http.StatusOK)

	request(t, http.MethodPost, baseURL+"/admin/v1/admin-groups", rootToken, map[string]any{
		"name": "integration-read-" + suffix, "description": "duplicate", "permissionCodes": []string{"system.admin.read"},
	}, http.StatusConflict)

	username := "integration-admin-" + suffix
	password := "Integration!" + suffix
	admin := decodeData[createdResource](t, request(t, http.MethodPost, baseURL+"/admin/v1/admins", rootToken, map[string]any{
		"username": username, "displayName": "Integration Admin", "password": password, "status": "enabled", "groupIds": []int{groupOne, groupTwo},
	}, http.StatusOK))
	request(t, http.MethodPost, baseURL+"/admin/v1/admins", rootToken, map[string]any{
		"username": username, "displayName": "Duplicate", "password": password, "status": "enabled", "groupIds": []int{groupOne},
	}, http.StatusConflict)

	login(t, baseURL, username, "wrong-password", http.StatusUnauthorized)
	adminToken := login(t, baseURL, username, password, http.StatusOK)
	principal := decodeData[adminPrincipal](t, request(t, http.MethodGet, baseURL+"/admin/v1/auth/me", adminToken, nil, http.StatusOK))
	assertPermissions(t, principal.Permissions, "system.admin.read", "system.admin-group.read")
	request(t, http.MethodPost, baseURL+"/admin/v1/admins", adminToken, map[string]any{}, http.StatusForbidden)
	request(t, http.MethodPost, baseURL+"/admin/v1/auth/logout", adminToken, nil, http.StatusOK)
	request(t, http.MethodGet, baseURL+"/admin/v1/auth/me", adminToken, nil, http.StatusUnauthorized)

	request(t, http.MethodDelete, fmt.Sprintf("%s/admin/v1/admins/%d", baseURL, admin.ID), rootToken, nil, http.StatusOK)
	request(t, http.MethodGet, fmt.Sprintf("%s/admin/v1/admins/%d", baseURL, admin.ID), rootToken, nil, http.StatusNotFound)
	request(t, http.MethodGet, baseURL+"/admin/v1/operation-logs?action=admin.create", rootToken, nil, http.StatusOK)
	request(t, http.MethodGet, baseURL+"/admin/v1/login-logs?username="+username, rootToken, nil, http.StatusOK)
}

func createGroup(t *testing.T, baseURL, token, name string, permissions []string) int {
	t.Helper()
	response := request(t, http.MethodPost, baseURL+"/admin/v1/admin-groups", token, map[string]any{
		"name": name, "description": "integration test", "permissionCodes": permissions,
	}, http.StatusOK)
	return decodeData[createdResource](t, response).ID
}

func login(t *testing.T, baseURL, username, password string, status int) string {
	t.Helper()
	response := request(t, http.MethodPost, baseURL+"/admin/v1/auth/login", "", map[string]string{"username": username, "password": password}, status)
	if status != http.StatusOK {
		return ""
	}
	data := decodeData[struct {
		AccessToken string `json:"accessToken"`
	}](t, response)
	if data.AccessToken == "" {
		t.Fatal("login response did not include accessToken")
	}
	return data.AccessToken
}

func request(t *testing.T, method, url, token string, body any, status int) apiEnvelope {
	t.Helper()
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	response, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != status {
		t.Fatalf("%s %s status=%d want=%d body=%s", method, url, response.StatusCode, status, payload)
	}
	var envelope apiEnvelope
	if err = json.Unmarshal(payload, &envelope); err != nil {
		t.Fatalf("decode response: %v body=%s", err, payload)
	}
	return envelope
}

func decodeData[T any](t *testing.T, envelope apiEnvelope) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(envelope.Data, &value); err != nil {
		t.Fatalf("decode data: %v data=%s", err, envelope.Data)
	}
	return value
}

func assertPermissions(t *testing.T, actual []string, expected ...string) {
	t.Helper()
	set := make(map[string]bool, len(actual))
	for _, permission := range actual {
		set[permission] = true
	}
	for _, permission := range expected {
		if !set[permission] {
			t.Fatalf("permission %q missing from %#v", permission, actual)
		}
	}
}

func requireIntegration(t *testing.T) {
	t.Helper()
	if os.Getenv("RUN_INTEGRATION") != "1" {
		t.Skip("set RUN_INTEGRATION=1 to run external integration tests")
	}
}
