package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Once a day SignalHop asks GitHub for the newest release, so the page can say an
// update is out. It never updates itself: the container updates by pulling the new
// image tag. UPDATE_CHECK=off turns the check off.

const releasesURL = "https://api.github.com/repos/ZachCurry13/SignalHop/releases/latest"

var newerVersion atomic.Value // string: a newer release, or ""

var semverRe = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)$`)

// newer says whether release b is newer than a; both like 1.2.3 (a "v" is allowed).
func newer(a, b string) bool {
	ma, mb := semverRe.FindStringSubmatch(a), semverRe.FindStringSubmatch(b)
	if ma == nil || mb == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		x, _ := strconv.Atoi(ma[i])
		y, _ := strconv.Atoi(mb[i])
		if x != y {
			return y > x
		}
	}
	return false
}

func checkUpdates(ctx context.Context, url string) {
	newerVersion.Store("")
	if strings.EqualFold(os.Getenv("UPDATE_CHECK"), "off") || !semverRe.MatchString(version) {
		return // turned off, or a build by hand
	}
	for {
		wait := 24 * time.Hour
		if tag, err := latestRelease(ctx, url); err != nil {
			log.Printf("update check: %v", err)
			wait = time.Hour
		} else if newer(version, tag) {
			newerVersion.Store(strings.TrimPrefix(tag, "v"))
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func latestRelease(ctx context.Context, url string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("User-Agent", "SignalHop")
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var r struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&r); err != nil {
		return "", err
	}
	if !semverRe.MatchString(r.TagName) {
		return "", fmt.Errorf("unexpected tag %q", r.TagName)
	}
	return r.TagName, nil
}
