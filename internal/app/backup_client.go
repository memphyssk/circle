package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var (
	backupToken       = regexp.MustCompile("^[a-zA-Z0-9_-]{32,256}$")
	backupHash        = regexp.MustCompile("^[0-9a-f]{64}$")
	errBackupOffline  = errors.New("Can’t reach Circle Cloud. Check your connection and service address.")
	errBackupConflict = errors.New("A different backup is now current. Automatic uploads stopped to protect it.")
	errBackupResponse = errors.New("Circle Cloud did not confirm a complete copy. Check your service and storage.")
)

type backupVersion struct {
	ID      string `json:"id"`
	Size    int    `json:"size"`
	Created int64  `json:"created"`
}

func (v backupVersion) valid() bool {
	return backupHash.MatchString(v.ID) && v.Created > 0 && v.Size >= 40 && v.Size <= maxCiphertext
}

type cloudClient struct {
	origin, token string
	transport     http.RoundTripper
}

func (c cloudClient) valid() bool {
	return reportOrigin.MatchString(c.origin) && backupToken.MatchString(c.token) && !strings.HasPrefix(c.token, "sk-")
}
func (c cloudClient) request(ctx context.Context, path string, body []byte, parent string, limit int) ([]byte, error) {
	if !c.valid() {
		return nil, errors.New("Use the service’s HTTPS .up.railway.app address and dedicated backup token.")
	}
	method := "GET"
	if body != nil {
		method = "PUT"
	}
	req, err := http.NewRequestWithContext(ctx, method, c.origin+"/v1/backups"+path, bytes.NewReader(body))
	if err != nil {
		return nil, errBackupOffline
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "Circle-Backup/1")
	if body != nil {
		if parent == "" {
			parent = "empty"
		}
		req.Header.Set("X-Circle-Parent", parent)
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	client := http.Client{Timeout: 4 * time.Minute, Transport: c.transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, errBackupOffline
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 200:
	case 201:
		if body == nil {
			return nil, errBackupResponse
		}
	case 401, 403:
		return nil, errors.New("The backup token was rejected.")
	case 409:
		return nil, errBackupConflict
	case 413:
		return nil, errBackupSize
	case 507:
		return nil, errors.New("Circle Cloud storage is full. Increase the Railway volume size.")
	default:
		return nil, errBackupResponse
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, int64(limit)+1))
	if err != nil || len(raw) > limit {
		return nil, errBackupResponse
	}
	return raw, nil
}
func (c cloudClient) list(ctx context.Context) ([]backupVersion, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	raw, err := c.request(ctx, "", nil, "", 4096)
	if err != nil {
		return nil, err
	}
	var obj struct {
		Versions []backupVersion `json:"versions"`
	}
	if json.Unmarshal(raw, &obj) != nil || obj.Versions == nil || len(obj.Versions) > 5 {
		return nil, errBackupResponse
	}
	seen := map[string]bool{}
	for _, v := range obj.Versions {
		if !v.valid() || seen[v.ID] {
			return nil, errBackupResponse
		}
		seen[v.ID] = true
	}
	return obj.Versions, nil
}
func (c cloudClient) fetch(ctx context.Context, v backupVersion) ([]byte, error) {
	if !v.valid() {
		return nil, errBackupResponse
	}
	data, err := c.request(ctx, "/"+v.ID, nil, "", v.Size)
	if err != nil {
		return nil, err
	}
	if len(data) != v.Size || digest(data) != v.ID {
		return nil, errBackupResponse
	}
	return data, nil
}
func (c cloudClient) put(ctx context.Context, data []byte, parent string) (backupVersion, error) {
	var v backupVersion
	raw, err := c.request(ctx, "", data, parent, 2048)
	if err != nil {
		return v, err
	}
	if json.Unmarshal(raw, &v) != nil || !v.valid() || v.ID != digest(data) || v.Size != len(data) {
		return v, errBackupResponse
	}
	return v, nil
}
