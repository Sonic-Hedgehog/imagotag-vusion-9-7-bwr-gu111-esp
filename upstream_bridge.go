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
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The current display firmware uses a single provisioned Spectra device.
// Its MAC is encoded least-significant byte first in the AP-to-AP protocol.
var spectramac = [8]byte{0x97, 0, 0, 0, 0, 0, 0, 0x02}

const wifiTagName = `ESP 9.7" BRW`

type upstreamBridge struct {
	httpAddress      string
	udpAddress       string
	client           http.Client
	proxy            *httputil.ReverseProxy
	mu               sync.Mutex
	frame            []byte
	etag             string
	awaitingAck      bool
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
	return &upstreamBridge{
		httpAddress: address,
		udpAddress:  udpAddress,
		client:      http.Client{Transport: transport, Timeout: 7 * time.Second},
		proxy:       proxy,
	}, nil
}

func (b *upstreamBridge) customizeTagUI(virtualRadio bool) {
	direct := b.proxy.Director
	b.proxy.Director = func(request *http.Request) {
		direct(request)
		if request.URL.Path == "/main.js" {
			request.Header.Del("Accept-Encoding")
			request.Header.Del("If-None-Match")
			request.Header.Del("If-Modified-Since")
		}
	}
	b.proxy.ModifyResponse = func(response *http.Response) error {
		if response.Request.URL.Path != "/main.js" || response.StatusCode != http.StatusOK {
			return nil
		}
		script, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil {
			return err
		}
		if virtualRadio {
			script = bytes.Replace(script, []byte(`state: "AP without radio", color: "green", icon: "wifi_off"`),
				[]byte(`state: "VAP Mode", color: "green", icon: "wifi"`), 1)
			script = bytes.Replace(script, []byte("radioFw}` : 'none');"), []byte("radioFw}` : 'VAP Mode');"), 1)
		}
		script = bytes.Replace(script, []byte("if (element.batteryMv != 0 && element.batteryMv != 1337) {"),
			[]byte("if (tagmac !== '"+demoMAC+"' && element.batteryMv != 0 && element.batteryMv != 1337) {"), 1)
		const received = "$('#tag' + tagmac + ' .received').innerHTML = statusline;"
		script = bytes.Replace(script, []byte(received), []byte(received+
			" if (tagmac === '"+demoMAC+"') appendVapBattery(div.querySelector('.received'), element.batteryMv);"), 1)
		script = append(script, `

function appendVapBattery(received, reportedMv) {
	const battery = document.createElement("span");
	received.appendChild(battery);
	const render = (mv, pct) => {
		battery.textContent = ", Batterie: " + (mv >= 1700 ? (mv / 1000).toFixed(2) + " V" : "kein Messwert");
		if (mv >= 1700 && pct >= 0) battery.textContent += " · " + pct + " %";
	};
	render(reportedMv, -1);
	fetch("device/status", {cache: "no-store"})
		.then(reply => reply.ok ? reply.json() : null)
		.then(sample => {
			if (!sample?.tagMac) return;
			render(sample.batteryMv, sample.batteryPct);
			if (Number.isInteger(sample.batteryAdcMv)) battery.title = "GPIO 34: " + sample.batteryAdcMv + " mV";
		})
		.catch(() => {});
}
`...)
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
	if alias := db.Tags[0].Alias; alias != "" && alias != "Lidl-9.7" {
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

func (b *upstreamBridge) checkIn(battery, rssi int) error {
	// PKT_AVAIL_DATA_INFO followed by packed espAvailDataReq/AvailDataReq.
	packet := make([]byte, 31)
	packet[0] = 0xE6
	copy(packet[2:10], spectramac[:])
	packet[12] = byte(int8(rssi))
	binary.LittleEndian.PutUint16(packet[14:16], uint16(battery))
	packet[16] = 0x2E // OEPL M3 9.7 BWR, 960 × 672, rotatebuffer 2.
	packet[19] = 1    // Select uncompressed one- or two-plane output.
	return b.sendPacket(packet)
}

func (b *upstreamBridge) acknowledge() error {
	packet := make([]byte, 10)
	packet[0] = 0xEA // PKT_XFER_COMPLETE
	copy(packet[2:], spectramac[:])
	return b.sendPacket(packet)
}

func (b *upstreamBridge) refreshFrame(ctx context.Context) (bool, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, b.httpAddress+"/getdata?mac="+demoMAC, nil)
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
		b.awaitingAck = true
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
	rssi, err := strconv.Atoi(r.URL.Query().Get("rssi"))
	if err != nil || rssi > -1 || rssi < -127 {
		rssi = -50 // Legacy firmware does not report RSSI.
	}
	if mac, err := net.ParseMAC(r.Header.Get("X-Lidl-MAC")); err == nil && len(mac) == 6 &&
		net.ParseIP(r.Header.Get("X-Lidl-IP")) != nil {
		percent, err := strconv.Atoi(r.URL.Query().Get("batteryPct"))
		if err != nil || percent < -1 || percent > 100 || battery == 0 {
			percent = -1
		}
		var adcMv *int
		if value, err := strconv.Atoi(r.URL.Query().Get("batteryAdcMv")); err == nil && value >= 0 && value <= 3300 {
			adcMv = &value
		}
		name := ""
		if r.Header.Get("X-Lidl-Name") == wifiTagName {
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
		}
		b.lastCheckin = wifiCheckin{
			TagMAC: demoMAC, Name: name, WiFiMAC: mac.String(), IP: r.Header.Get("X-Lidl-IP"),
			At: time.Now().UTC(), BatteryMV: battery, BatteryPct: percent, BatteryADCMV: adcMv, RSSI: rssi,
			LastFrame: r.Header.Get("If-None-Match"),
		}
		log.Printf("Lidl WLAN check-in: %s at %s", mac, b.lastCheckin.IP)
	}
	if err := b.checkIn(battery, rssi); err != nil {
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
	if native && b.awaitingAck && r.Header.Get("If-None-Match") == b.etag {
		if err := b.acknowledge(); err != nil {
			log.Printf("OpenEPaperLink transfer acknowledgement: %v", err)
		} else {
			b.awaitingAck = false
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
	var mirrored []byte
	if err := copyOfRequest.ParseMultipartForm(maxImage + (64 << 10)); err == nil {
		defer copyOfRequest.MultipartForm.RemoveAll()
		if strings.EqualFold(copyOfRequest.FormValue("mac"), demoMAC) {
			if file, _, err := copyOfRequest.FormFile("file"); err == nil {
				data, err := io.ReadAll(io.LimitReader(file, maxImage+1))
				file.Close()
				if err == nil && len(data) <= maxImage {
					mirrored, _ = makeFrame(data, http.DetectContentType(data))
				}
			}
		}
	}
	request, err := http.NewRequestWithContext(r.Context(), "POST", b.httpAddress+"/imgupload", bytes.NewReader(body))
	if err != nil {
		http.Error(w, "invalid upstream URL", http.StatusBadGateway)
		return
	}
	request.Header.Set("Content-Type", r.Header.Get("Content-Type"))
	response, err := b.client.Do(request)
	if err != nil {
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
