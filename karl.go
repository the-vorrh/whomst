package whomst

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
)

// karlIdentity is one identity from Karl's typed identify operation.
type karlIdentity struct {
	Key      string `json:"key"`
	Platform string `json:"platform"`
	Native   string `json:"native"`
}

// identifyReply is what Karl's identify endpoint gives back.
type identifyReply struct {
	Identities []karlIdentity `json:"identities"`
	Reason     string         `json:"reason,omitempty"`
}

// newRequest is http.NewRequestWithContext, replaced by tests.
var newRequest = http.NewRequestWithContext

// KarlIndex adapts Karl's typed read-only socket operation to Index.
type KarlIndex struct {
	client *http.Client
}

// OpenKarl makes a read-only client of the Karl serving in dir.
func OpenKarl(_ context.Context, dir string) (*KarlIndex, error) {
	if dir == "" {
		return nil, ErrNoIndex
	}
	socket := filepath.Join(dir, "karl.sock")
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", socket)
	}
	transport := &http.Transport{DialContext: dial, DisableKeepAlives: true}
	return &KarlIndex{client: &http.Client{Transport: transport}}, nil
}

// Identify asks Karl's typed identify operation which sessions a ref means.
func (k *KarlIndex) Identify(
	ctx context.Context, ref string,
) ([]Session, error) {
	body := []byte(`{"asked":` + strconv.Quote(ref) + `}`)
	request, err := newRequest(ctx, http.MethodPost,
		"http://karl/identify", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := k.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	var reply identifyReply
	err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).
		Decode(&reply)
	if err != nil {
		return nil, fmt.Errorf("whomst: read karl identify: %w", err)
	}
	if reply.Reason != "" {
		return nil, errors.New(reply.Reason)
	}
	out := make([]Session, len(reply.Identities))
	for i, one := range reply.Identities {
		out[i] = Session{Key: one.Key, Harness: one.Platform,
			Native: one.Native}
	}
	return out, nil
}
