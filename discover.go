package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"log"
	"net"
	"net/http"
	"time"
)

// SiliconDust's own lookup: lists tuners behind the same internet address as the caller.
const cloudDiscoverURL = "https://api.hdhomerun.com/discover"

type tunerInfo struct {
	Host     string `json:"host"`
	DeviceID string `json:"deviceId"`
	Name     string `json:"name"`
	Model    string `json:"model"`
	Tuners   int    `json:"tuners"`
	auth     string // DeviceAuth: lets SiliconDust's guide serve this tuner; never sent to the page
}

var probeClient = &http.Client{Timeout: 3 * time.Second}

// probe checks a candidate address; only a real HDHomeRun tuner passes.
func probe(host string) (*tunerInfo, error) {
	if err := validHost(host); err != nil {
		return nil, err
	}
	resp, err := probeClient.Get("http://" + host + "/discover.json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", host, resp.Status)
	}
	var d struct {
		FriendlyName, ModelNumber, DeviceID, DeviceAuth string
		TunerCount                                      int
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&d); err != nil {
		return nil, fmt.Errorf("%s is not an HDHomeRun: %w", host, err)
	}
	if d.DeviceID == "" || d.TunerCount == 0 {
		return nil, fmt.Errorf("%s is not an HDHomeRun tuner", host)
	}
	return &tunerInfo{Host: host, DeviceID: d.DeviceID, Name: d.FriendlyName, Model: d.ModelNumber, Tuners: d.TunerCount, auth: d.DeviceAuth}, nil
}

// discover finds tuners from the cloud list, then by LAN broadcast if that found none.
// Every address is probed before it is trusted.
func discover(cloudURL string) []tunerInfo {
	for _, source := range []func() []string{
		func() []string { return cloudCandidates(cloudURL) },
		func() []string { return broadcastCandidates(1500 * time.Millisecond) },
	} {
		if found := probeAll(source()); len(found) > 0 {
			return found
		}
	}
	return nil
}

func probeAll(hosts []string) []tunerInfo {
	var found []tunerInfo
	seen := map[string]bool{}
	for _, h := range hosts {
		t, err := probe(h)
		if err != nil {
			log.Printf("discovery: skipping %s: %v", h, err)
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				break // network looks down; don't wait on the rest
			}
			continue
		}
		if !seen[t.DeviceID] {
			seen[t.DeviceID] = true
			found = append(found, *t)
		}
	}
	return found
}

func cloudCandidates(url string) []string {
	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "SignalHop") // the service refuses Go's default client name
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("discovery: cloud lookup failed: %v", err)
		return nil
	}
	defer resp.Body.Close()
	var list []struct{ DeviceID, LocalIP string }
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&list) != nil {
		log.Printf("discovery: cloud lookup gave no usable answer (%s)", resp.Status)
		return nil
	}
	var hosts []string
	for _, d := range list {
		// DVR storage entries have no DeviceID; addresses must be plain IPv4.
		if ip := net.ParseIP(d.LocalIP); d.DeviceID != "" && ip != nil && ip.To4() != nil {
			hosts = append(hosts, ip.String())
		}
	}
	return hosts
}

// HDHomeRun discovery protocol: [type BE16][length BE16][payload][CRC32 LE].
func hdhrPacket(typ uint16, payload []byte) []byte {
	p := binary.BigEndian.AppendUint16(nil, typ)
	p = binary.BigEndian.AppendUint16(p, uint16(len(payload)))
	p = append(p, payload...)
	return binary.LittleEndian.AppendUint32(p, crc32.ChecksumIEEE(p))
}

func validReply(b []byte) bool {
	if len(b) < 8 {
		return false
	}
	n := int(binary.BigEndian.Uint16(b[2:4]))
	return len(b) == 4+n+4 && binary.BigEndian.Uint16(b[0:2]) == 0x0003 &&
		binary.LittleEndian.Uint32(b[4+n:]) == crc32.ChecksumIEEE(b[:4+n])
}

// broadcastCandidates only reaches the LAN when the container uses host networking.
func broadcastCandidates(wait time.Duration) []string {
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return nil
	}
	defer conn.Close()
	// Ask for device type "tuner" (1), any device ID.
	req := hdhrPacket(0x0002, []byte{0x01, 4, 0, 0, 0, 1, 0x02, 4, 0xff, 0xff, 0xff, 0xff})
	if _, err := conn.WriteToUDP(req, &net.UDPAddr{IP: net.IPv4bcast, Port: 65001}); err != nil {
		log.Printf("discovery: LAN broadcast failed: %v", err)
		return nil
	}
	conn.SetReadDeadline(time.Now().Add(wait))
	var hosts []string
	buf := make([]byte, 2048)
	for {
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			return hosts
		}
		if validReply(buf[:n]) {
			hosts = append(hosts, addr.IP.String())
		}
	}
}
