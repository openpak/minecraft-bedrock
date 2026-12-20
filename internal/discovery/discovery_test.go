package discovery

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDiscoveryPlayFabTitleByBuild(t *testing.T) {
	h := &Handler{}

	tests := []struct {
		name      string
		path      string
		wantTitle string
	}{
		{
			name:      "Minecraft Bedrock 1.26.71",
			path:      "/api/v1.0/discovery/MinecraftPE/builds/1.26.71",
			wantTitle: "20CA2",
		},
		{
			name:      "Minecraft Legends 1.18.19068",
			path:      "/api/v1.0/discovery/MinecraftPE/builds/1.18.19068",
			wantTitle: "1401D",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "https://client.discovery.minecraft-services.net"+tc.path, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d, want 200", rec.Code)
			}
			var out struct {
				Result struct {
					ServiceEnvironments map[string]map[string]map[string]any `json:"serviceEnvironments"`
				} `json:"result"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			for _, svc := range []string{"auth", "store", "entitlements", "persona"} {
				got, _ := out.Result.ServiceEnvironments[svc]["prod"]["playfabTitleId"].(string)
				if got != tc.wantTitle {
					t.Errorf("%s playfabTitleId=%q, want %q", svc, got, tc.wantTitle)
				}
			}
		})
	}
}
