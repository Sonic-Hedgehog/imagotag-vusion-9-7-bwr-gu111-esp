package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The bridge serves one provisioned Wi-Fi display.
// Its MAC is encoded least-significant byte first in the AP-to-AP protocol.
var wifiTagMAC = [8]byte{0x97, 0, 0, 0, 0, 0, 0, 0x02}

const wifiTagName = "Imagotag VUSION 9.7 BWR GU111 - ESP"
const legacyWifiTagName = `ESP 9.7" BRW`

type upstreamBridge struct {
	httpAddress      string
	udpAddress       string
	client           http.Client
	uploadClient     http.Client
	uploadJPEGMax    int
	proxy            *httputil.ReverseProxy
	mu               sync.Mutex
	frame            []byte
	etag             string
	mirrorFrame      []byte
	mirrorETag       string
	lastCheckin      wifiCheckin
	aliasSyncStarted bool
}

type wifiCheckin struct {
	TagMAC       string    `json:"tagMac"`
	Name         string    `json:"name,omitempty"`
	WiFiMAC      string    `json:"wifiMac"`
	IP           string    `json:"ip"`
	At           time.Time `json:"at"`
	BatteryMV    int       `json:"batteryMv"`
	BatteryPct   int       `json:"batteryPct"`
	BatteryADCMV *int      `json:"batteryAdcMv,omitempty"`
	RSSI         int       `json:"rssi"`
	TemperatureC *float64  `json:"temperatureC,omitempty"`
	PollSeconds  int       `json:"pollSeconds,omitempty"`
	WakeReason   *uint8    `json:"wakeReason,omitempty"`
	LastFrame    string    `json:"lastFrame"`
}

func newUpstreamBridge(address, udpAddress string) (*upstreamBridge, error) {
	target, err := url.Parse(address)
	if err != nil || target.Host == "" || target.Scheme != "http" {
		return nil, fmt.Errorf("invalid OpenEPaperLink HTTP address %q", address)
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DisableKeepAlives = true
	transport.ResponseHeaderTimeout = 5 * time.Second
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = transport
	uploadTransport := transport.Clone()
	uploadTransport.ResponseHeaderTimeout = 12 * time.Second
	bridge := &upstreamBridge{
		httpAddress:  address,
		udpAddress:   udpAddress,
		client:       http.Client{Transport: transport, Timeout: 7 * time.Second},
		uploadClient: http.Client{Transport: uploadTransport, Timeout: 18 * time.Second},
		proxy:        proxy,
	}
	proxy.ModifyResponse = bridge.addTelemetryToTagDB
	return bridge, nil
}

func (b *upstreamBridge) customizeVAPUI() {
	direct := b.proxy.Director
	b.proxy.Director = func(request *http.Request) {
		direct(request)
		if request.URL.Path == "/main.js" {
			request.Header.Del("Accept-Encoding")
			request.Header.Del("If-None-Match")
			request.Header.Del("If-Modified-Since")
		}
	}
	modifyResponse := b.proxy.ModifyResponse
	b.proxy.ModifyResponse = func(response *http.Response) error {
		if response.Request.URL.Path != "/main.js" || response.StatusCode != http.StatusOK {
			return modifyResponse(response)
		}
		script, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil {
			return err
		}
		script = bytes.Replace(script, []byte(`state: "AP without radio", color: "green", icon: "wifi_off"`),
			[]byte(`state: "VAP Mode", color: "green", icon: "wifi"`), 1)
		script = bytes.Replace(script, []byte("radioFw}` : 'none');"), []byte("radioFw}` : 'VAP Mode');"), 1)
		const received = "$('#tag' + tagmac + ' .received').innerHTML = statusline;"
		script = bytes.Replace(script, []byte(received), []byte(
			"if (Number.isFinite(element.chipTemperatureC)) statusline += `, Chip ${element.chipTemperatureC.toFixed(1)} °C`;\n\t\t\t"+received), 1)
		response.Body = io.NopCloser(bytes.NewReader(script))
		response.ContentLength = int64(len(script))
		response.Header.Set("Content-Length", strconv.Itoa(len(script)))
		response.Header.Del("ETag")
		response.Header.Del("Last-Modified")
		return nil
	}
}

func (b *upstreamBridge) syncTagAlias() error {
	response, err := b.client.Get(b.httpAddress + "/get_db?mac=" + demoMAC)
	if err != nil {
		return err
	}
	var db struct {
		Tags []struct {
			Alias string `json:"alias"`
		} `json:"tags"`
	}
	err = json.NewDecoder(response.Body).Decode(&db)
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("tag lookup returned HTTP %d", response.StatusCode)
	}
	if err != nil {
		return err
	}
	if len(db.Tags) == 0 {
		return fmt.Errorf("tag %s is awaiting registration", demoMAC)
	}
	switch db.Tags[0].Alias {
	case "", legacyWifiTagName, "Lidl-9.7":
	default:
		return nil
	}
	form := url.Values{"mac": {demoMAC}, "alias": {wifiTagName}}
	response, err = b.client.PostForm(b.httpAddress+"/save_cfg", form)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	reply, err := io.ReadAll(io.LimitReader(response.Body, 256))
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK || strings.TrimSpace(string(reply)) != "Ok, saved" {
		return fmt.Errorf("tag alias was not saved (HTTP %d)", response.StatusCode)
	}
	return nil
}

func (b *upstreamBridge) sendPacket(packet []byte) error {
	socket, err := net.DialTimeout("udp4", b.udpAddress, time.Second)
	if err != nil {
		return err
	}
	defer socket.Close()
	if err = socket.SetWriteDeadline(time.Now().Add(time.Second)); err != nil {
		return err
	}
	_, err = socket.Write(packet)
	return err
}

func (b *upstreamBridge) checkIn(battery, rssi int, temperature *float64) error {
	// PKT_AVAIL_DATA_INFO followed by packed espAvailDataReq/AvailDataReq.
	packet := make([]byte, 31)
	packet[0] = 0xE6
	copy(packet[2:10], wifiTagMAC[:])
	packet[12] = byte(int8(rssi))
	if temperature != nil {
		packet[13] = byte(int8(math.Round(*temperature)))
	}
	binary.LittleEndian.PutUint16(packet[14:16], uint16(battery))
	packet[16] = 0x2E // OEPL M3 9.7 BWR, 960 × 672, rotatebuffer 2.
	packet[19] = 1    // Select uncompressed one- or two-plane output.
	return b.sendPacket(packet)
}

func (b *upstreamBridge) acknowledge() error {
	packet := make([]byte, 10)
	packet[0] = 0xEA // PKT_XFER_COMPLETE
	copy(packet[2:], wifiTagMAC[:])
	return b.sendPacket(packet)
}

func (b *upstreamBridge) refreshFrame(ctx context.Context) (bool, error) {
	// Version zero selects the oldest queued item. Omitting md5 reads the AP's legacy per-tag file.
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, b.httpAddress+"/getdata?mac="+demoMAC+"&md5=0000000000000000", nil)
	if err != nil {
		return false, err
	}
	response, err := b.client.Do(request)
	if err != nil {
		return false, err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusNotFound, http.StatusBadRequest: // The upstream AP has no pending image.
		return false, nil
	case http.StatusOK:
	default:
		return false, fmt.Errorf("OpenEPaperLink /getdata returned HTTP %d", response.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, 4*planeBytes+1))
	if err != nil {
		return false, err
	}
	if len(raw) != 2*planeBytes && len(raw) != 4*planeBytes {
		return false, fmt.Errorf("unsupported OpenEPaperLink frame size %d", len(raw))
	}
	digest := md5.Sum(raw)
	etag := "\"" + hex.EncodeToString(digest[:]) + "\""
	if etag != b.etag {
		b.frame = splitUpstreamFrame(raw)
		b.etag = etag
		// After the native queue drains, keep the current AP frame instead of
		// returning to a previously mirrored upload.
		b.mirrorFrame = nil
		b.mirrorETag = ""
	}
	return true, nil
}

func splitUpstreamFrame(raw []byte) []byte {
	result := make([]byte, 4*planeBytes)
	// Tag type 2E is streamed rotated 180 degrees. Restore landscape order,
	// then pack separate black/red planes for each of the two controllers.
	for plane := 0; plane < len(raw)/(2*planeBytes); plane++ {
		for y := 0; y < panelHeight; y++ {
			for x := 0; x < panelWidth; x++ {
				i := (panelHeight-1-y)*panelWidth + panelWidth - 1 - x
				if raw[plane*2*planeBytes+i/8]&(0x80>>(i%8)) != 0 {
					offset := (x/(panelWidth/2))*2*planeBytes + plane*planeBytes + y*rowBytes + (x%(panelWidth/2))/8
					result[offset] |= 0x80 >> (x % 8)
				}
			}
		}
	}
	return result
}

func (b *upstreamBridge) deviceFrame(w http.ResponseWriter, r *http.Request, battery int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	query := r.URL.Query()
	rssi, err := strconv.Atoi(query.Get("rssi"))
	if err != nil || rssi > -1 || rssi < -127 {
		rssi = -50 // Legacy firmware does not report RSSI.
	}
	wifiMAC := r.Header.Get("X-VUSION-MAC")
	wifiIP := r.Header.Get("X-VUSION-IP")
	reportedName := r.Header.Get("X-VUSION-Name")
	if wifiMAC == "" {
		wifiMAC = r.Header.Get("X-Lidl-MAC")
		wifiIP = r.Header.Get("X-Lidl-IP")
		reportedName = r.Header.Get("X-Lidl-Name")
	}
	var temperature *float64
	if mac, err := net.ParseMAC(wifiMAC); err == nil && len(mac) == 6 && net.ParseIP(wifiIP) != nil {
		percent, err := strconv.Atoi(query.Get("batteryPct"))
		if err != nil || percent < -1 || percent > 100 || battery == 0 {
			percent = -1
		}
		var adcMv *int
		if value, err := strconv.Atoi(query.Get("batteryAdcMv")); err == nil && value >= 0 && value <= 3300 {
			adcMv = &value
		}
		if value, err := strconv.ParseFloat(query.Get("temperatureC"), 64); err == nil && value >= -40 && value <= 125 {
			temperature = &value
		}
		pollSeconds, err := strconv.Atoi(query.Get("pollSeconds"))
		if err != nil || pollSeconds < 60 || pollSeconds > 720*60 {
			pollSeconds = 0
		}
		var wakeReason *uint8
		if value, err := strconv.ParseUint(query.Get("wakeReason"), 10, 8); err == nil && (value == 0 || value == 1 || value == 254) {
			reason := uint8(value)
			wakeReason = &reason
		}
		name := ""
		if reportedName == wifiTagName {
			name = wifiTagName
			if !b.aliasSyncStarted {
				b.aliasSyncStarted = true
				go func() {
					if err := b.syncTagAlias(); err != nil {
						log.Printf("OpenEPaperLink tag alias: %v", err)
						b.mu.Lock()
						b.aliasSyncStarted = false
						b.mu.Unlock()
					}
				}()
			}
		} else if reportedName == legacyWifiTagName {
			name = legacyWifiTagName
		}
		b.lastCheckin = wifiCheckin{
			TagMAC: demoMAC, Name: name, WiFiMAC: mac.String(), IP: wifiIP,
			At: time.Now().UTC(), BatteryMV: battery, BatteryPct: percent, BatteryADCMV: adcMv, RSSI: rssi,
			TemperatureC: temperature, PollSeconds: pollSeconds, WakeReason: wakeReason,
			LastFrame: r.Header.Get("If-None-Match"),
		}
		log.Printf("VUSION WLAN check-in: %s at %s", mac, wifiIP)
	}
	if err := b.checkIn(battery, rssi, temperature); err != nil {
		log.Printf("OpenEPaperLink check-in forwarding: %v", err)
		writeDeviceFrame(w, r, nil, "")
		return nil
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4500*time.Millisecond)
	defer cancel()
	native, err := b.refreshFrame(ctx)
	if err != nil {
		log.Printf("OpenEPaperLink frame unavailable: %v", err)
		if len(b.mirrorFrame) == 0 {
			writeDeviceFrame(w, r, nil, "")
			return nil
		}
	}
	if native && r.Header.Get("If-None-Match") == b.etag {
		if err := b.acknowledge(); err != nil {
			log.Printf("OpenEPaperLink transfer acknowledgement: %v", err)
		}
	}
	if !native && len(b.mirrorFrame) != 0 {
		writeDeviceFrame(w, r, b.mirrorFrame, b.mirrorETag)
		return nil
	}
	writeDeviceFrame(w, r, b.frame, b.etag)
	return nil
}

func (b *upstreamBridge) deviceStatus(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, b.lastCheckin)
}

func (b *upstreamBridge) forwardImage(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxImage+(64<<10)))
	if err != nil {
		http.Error(w, "invalid or oversized multipart body", http.StatusBadRequest)
		return
	}
	copyOfRequest := r.Clone(r.Context())
	copyOfRequest.Body = io.NopCloser(bytes.NewReader(body))
	contentType := r.Header.Get("Content-Type")
	var mirrored []byte
	if err := copyOfRequest.ParseMultipartForm(maxImage + (64 << 10)); err == nil {
		defer copyOfRequest.MultipartForm.RemoveAll()
		if strings.EqualFold(copyOfRequest.FormValue("mac"), demoMAC) {
			if file, header, err := copyOfRequest.FormFile("file"); err == nil {
				data, err := io.ReadAll(io.LimitReader(file, maxImage+1))
				file.Close()
				if err == nil && len(data) <= maxImage {
					mime := http.DetectContentType(data)
					mirrored, _ = makeFrame(data, mime)
					if len(mirrored) != 0 && b.uploadJPEGMax > 0 && len(data) > b.uploadJPEGMax && mime == "image/jpeg" {
						body, contentType, err = compactJPEGUpload(copyOfRequest.MultipartForm.Value, header.Filename, data, b.uploadJPEGMax)
						if err != nil {
							log.Printf("OpenEPaperLink upload preparation: %v", err)
							http.Error(w, "could not prepare JPEG for the AP", http.StatusUnprocessableEntity)
							return
						}
					}
				}
			}
		}
	}
	request, err := http.NewRequestWithContext(r.Context(), "POST", b.httpAddress+"/imgupload", bytes.NewReader(body))
	if err != nil {
		http.Error(w, "invalid upstream URL", http.StatusBadGateway)
		return
	}
	request.Header.Set("Content-Type", contentType)
	response, err := b.uploadClient.Do(request)
	if err != nil {
		log.Printf("OpenEPaperLink upload (%d bytes): %v", len(body), err)
		http.Error(w, "OpenEPaperLink upload unavailable", http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	if response.StatusCode >= 200 && response.StatusCode < 300 && len(mirrored) != 0 {
		b.mu.Lock()
		b.mirrorFrame = mirrored
		b.mirrorETag = fmt.Sprintf("\"%x\"", md5.Sum(mirrored))
		b.mu.Unlock()
	}
	for _, header := range []string{"Content-Type", "Retry-After"} {
		if value := response.Header.Get(header); value != "" {
			w.Header().Set(header, value)
		}
	}
	w.WriteHeader(response.StatusCode)
	io.Copy(w, response.Body)
}
