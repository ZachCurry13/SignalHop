package main

// The HDHomeRun control protocol (TCP 65001), used only to free a tuner that
// another device holds. Packets: type, length, tags (tag, length, value), CRC-32.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"net"
	"regexp"
	"strings"
	"time"
)

var tunerResRe = regexp.MustCompile(`^tuner[0-9]{1,2}$`)

const (
	ctlSetRequest = 4
	tagName       = 3
	tagValue      = 4
	tagError      = 5
)

func ctlPacket(name, value string) []byte {
	var p bytes.Buffer
	for _, tv := range [][2]any{{byte(tagName), name}, {byte(tagValue), value}} {
		v := tv[1].(string) + "\x00"
		p.WriteByte(tv[0].(byte))
		p.WriteByte(byte(len(v))) // names and values here are far below 128 bytes
		p.WriteString(v)
	}
	var pkt bytes.Buffer
	binary.Write(&pkt, binary.BigEndian, uint16(ctlSetRequest))
	binary.Write(&pkt, binary.BigEndian, uint16(p.Len()))
	pkt.Write(p.Bytes())
	binary.Write(&pkt, binary.LittleEndian, crc32.ChecksumIEEE(pkt.Bytes()))
	return pkt.Bytes()
}

// ctlError returns the tuner's error message in a reply, if any.
func ctlError(reply []byte) error {
	if len(reply) < 8 {
		return errors.New("the tuner sent no answer")
	}
	r := reply[4 : len(reply)-4]
	for len(r) >= 2 {
		t, l := r[0], int(r[1])
		if l > len(r)-2 || l >= 128 {
			break
		}
		if t == tagError {
			return errors.New(strings.TrimRight(string(r[2:2+l]), "\x00"))
		}
		r = r[2+l:]
	}
	return nil
}

func (d *device) ctlSet(name, value string) error {
	t := d.current()
	if t == nil {
		return errors.New("no tuner found yet")
	}
	host := t.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	c, err := net.DialTimeout("tcp", net.JoinHostPort(host, "65001"), 3*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := c.Write(ctlPacket(name, value)); err != nil {
		return err
	}
	head := make([]byte, 4) // the tuner keeps the connection open: read exactly one reply
	if _, err := io.ReadFull(c, head); err != nil {
		return err
	}
	n := int(binary.BigEndian.Uint16(head[2:]))
	if n > 3000 {
		return errors.New("the tuner sent a reply too long to read")
	}
	rest := make([]byte, n+4)
	if _, err := io.ReadFull(c, rest); err != nil {
		return err
	}
	return ctlError(append(head, rest...))
}

// freeTuner makes the tuner drop whatever another device is streaming from it:
// its lock is cleared, then its channel. That device's picture stops.
func (d *device) freeTuner(resource string) error {
	if !tunerResRe.MatchString(resource) {
		return errors.New("unknown tuner")
	}
	if err := d.ctlSet("/"+resource+"/lockkey", "force"); err != nil {
		return err
	}
	return d.ctlSet("/"+resource+"/channel", "none")
}
