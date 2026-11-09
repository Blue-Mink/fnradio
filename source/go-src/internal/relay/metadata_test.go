package relay

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Blue-Mink/fnradio/internal/core"
)

func TestHandleMetadataRadio(t *testing.T) {
	r := New(Options{})
	sid := "test-sid-001"
	r.mu.Lock()
	r.stations[sid] = map[string]any{
		"stationuuid": sid, "name": "Test Radio", "codec": "MP3", "bitrate": 128,
	}
	r.mu.Unlock()

	fake := core.FakeGUID(core.RadioGUID(sid))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/music/api/v1/track/metadata?guid="+fake, nil)
	r.handleMetadata(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d, want 200", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if body["code"].(float64) != 0 {
		t.Fatalf("code=%v, want 0", body["code"])
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("data missing or wrong type: %v", body["data"])
	}
	if _, ok := data["audioSpec"].(map[string]any); !ok {
		t.Fatalf("data.audioSpec missing: %v", data)
	}
	trk, ok := data["track"].(map[string]any)
	if !ok {
		t.Fatalf("data.track missing: %v", data)
	}
	if trk["guid"] != fake {
		t.Fatalf("track.guid=%v, want %v", trk["guid"], fake)
	}
}
