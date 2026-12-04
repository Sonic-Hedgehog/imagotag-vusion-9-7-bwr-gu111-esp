package main

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestSyncTagAlias(t *testing.T) {
	for _, test := range []struct {
		alias   string
		replace bool
	}{
		{alias: "", replace: true},
		{alias: legacyWifiTagName, replace: true},
		{alias: "Lidl-9.7", replace: true},
		{alias: wifiTagName},
		{alias: "Küche"},
	} {
		t.Run(test.alias, func(t *testing.T) {
			var updated atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/get_db":
					if r.URL.Query().Get("mac") != demoMAC {
						t.Error("tag lookup used a different MAC")
					}
					json.NewEncoder(w).Encode(map[string]any{"tags": []map[string]string{{"alias": test.alias}}})
				case "/save_cfg":
					updated.Store(true)
					if r.Method != http.MethodPost || r.FormValue("mac") != demoMAC || r.FormValue("alias") != wifiTagName {
						t.Error("alias update used an unexpected method, MAC or name")
					}
					w.Write([]byte("Ok, saved"))
				default:
					http.NotFound(w, r)
				}
			}))
			t.Cleanup(server.Close)

			bridge := &upstreamBridge{httpAddress: server.URL, client: http.Client{Timeout: time.Second}}
			if err := bridge.syncTagAlias(); err != nil {
				t.Fatal(err)
			}
			if updated.Load() != test.replace {
				t.Errorf("alias was updated = %t, want %t", updated.Load(), test.replace)
			}
		})
	}
}

func TestWiFiTelemetryUsesRealCheckinAndPreservesAPSchedule(t *testing.T) {
	temp := 38.6
	wake := uint8(1)
	bridge := &upstreamBridge{lastCheckin: wifiCheckin{
		TagMAC: demoMAC, At: time.Unix(1800000000, 0), TemperatureC: &temp,
		PollSeconds: 60, WakeReason: &wake, BatteryMV: 2890, RSSI: -67,
	}}
	payload := []byte(`{"tags":[{"mac":"0200000000000097","temperature":0,"isexternal":true,"lastseen":1799999900,"nextcheckin":1800000600,"contentMode":8,"nextupdate":1800004400}]}`)
	want := `{"tags":[{"RSSI":-67,"batteryMv":2890,"chipTemperatureC":38.6,"contentMode":8,"isexternal":false,"lastseen":1800000000,"mac":"0200000000000097","nextcheckin":1800000060,"nextupdate":1800004400,"temperature":38.6,"wakeupReason":1}]}`
	if got := string(bridge.mergeTagTelemetry(payload)); got != want {
		t.Fatalf("merged telemetry = %s, want %s", got, want)
	}
}

func TestNativeFrameStaysCurrentAfterQueueDrains(t *testing.T) {
	var queued atomic.Bool
	queued.Store(true)
	raw := make([]byte, 2*planeBytes)
	raw[0] = 0x80
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("md5") != "0000000000000000" {
			http.Error(w, "legacy per-tag file unavailable", http.StatusNotFound)
			return
		}
		if !queued.Load() {
			http.NotFound(w, r)
			return
		}
		w.Write(raw)
	}))
	t.Cleanup(server.Close)

	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { udp.Close() })
	bridge, err := newUpstreamBridge(server.URL, udp.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	bridge.mirrorFrame = make([]byte, 4*planeBytes)
	bridge.mirrorETag = `"old-upload"`

	request := httptest.NewRequest(http.MethodGet, "/device/frame", nil)
	first := httptest.NewRecorder()
	if err := bridge.deviceFrame(first, request, 0); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		request.Header.Set("If-None-Match", first.Header().Get("ETag"))
		response := httptest.NewRecorder()
		if err := bridge.deviceFrame(response, request, 0); err != nil {
			t.Fatal(err)
		}
		if response.Code != http.StatusNotModified {
			t.Fatalf("already displayed image returned HTTP %d", response.Code)
		}
	}
	request.Header.Del("If-None-Match")
	queued.Store(false)

	after := httptest.NewRecorder()
	if err := bridge.deviceFrame(after, request, 0); err != nil {
		t.Fatal(err)
	}
	if first.Code != http.StatusOK || after.Code != http.StatusOK ||
		first.Header().Get("ETag") == `"old-upload"` ||
		first.Header().Get("ETag") != after.Header().Get("ETag") ||
		!bytes.Equal(first.Body.Bytes(), after.Body.Bytes()) {
		t.Fatal("the current AP frame changed when its queue drained")
	}
	if err := udp.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	acknowledgements := 0
	var packet [31]byte
	for range 6 { // four check-ins and two acknowledgements
		if _, _, err := udp.ReadFromUDP(packet[:]); err != nil {
			t.Fatalf("only %d queued-image acknowledgements received: %v", acknowledgements, err)
		}
		if packet[0] == 0xEA {
			acknowledgements++
		}
	}
	if acknowledgements != 2 {
		t.Fatalf("got %d queued-image acknowledgements, want 2", acknowledgements)
	}
}
