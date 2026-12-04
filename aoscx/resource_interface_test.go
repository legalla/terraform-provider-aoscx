package aoscx

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// A physical port always exists: Create must apply the configured values and
// not write back the ones read from the switch.
func TestResourceInterfaceCreateOnExistingPortAppliesConfiguration(t *testing.T) {
	var mu sync.Mutex
	var patched map[string]interface{}

	mux := http.NewServeMux()
	mux.HandleFunc("/rest/v10.09/login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "id", Value: "abc"})
	})
	mux.HandleFunc("/rest/v10.09/logout", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("/rest/v10.09/system/interfaces", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	})
	mux.HandleFunc("/rest/v10.09/system/interfaces/1%2F1%2F1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch {
			raw, _ := io.ReadAll(r.Body)
			mu.Lock()
			json.Unmarshal(raw, &patched)
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Write([]byte(`{"name": "1/1/1", "description": "old", "admin": "down"}`))
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()

	res := Provider().ResourcesMap["aoscx_interface"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{
		"name": "1/1/1", "description": "new", "admin_state": "up",
	})
	session := newSwitchSession(strings.TrimPrefix(srv.URL, "https://"), "admin", "pwd")

	if diags := res.CreateContext(context.Background(), d, session); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}

	mu.Lock()
	defer mu.Unlock()
	if patched["description"] != "new" || patched["admin"] != "up" {
		t.Fatalf("configured values must be sent, got %v", patched)
	}
}
