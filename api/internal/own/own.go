// Package own is the service's own identity at the cloud it runs in: the
// account the service runs as, not an access lent by the operator. It is
// used only for the console's own things, the notebook and the queue
// (decision 60), never for a project.
package own

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Identity asks the place the service runs in for who it is.
type Identity struct {
	// BaseURL is where the cloud answers about the service itself; empty:
	// the address every Google service finds it at.
	BaseURL string
	Now     func() time.Time // nil: time.Now

	mu      sync.Mutex
	token   string
	ends    time.Time
	project string
}

const metadata = "http://metadata.google.internal"

func (i *Identity) ask(ctx context.Context, path string) ([]byte, error) {
	base := i.BaseURL
	if base == "" {
		base = metadata
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/computeMetadata/v1/"+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Metadata-Flavor", "Google")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("the service's own identity did not answer: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the service's own identity answered %d", res.StatusCode)
	}
	return body, nil
}

// Token returns an access of the service's own account, asked again when
// it is about to end.
func (i *Identity) Token(ctx context.Context) (string, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	now := time.Now
	if i.Now != nil {
		now = i.Now
	}
	if i.token != "" && now().Before(i.ends.Add(-time.Minute)) {
		return i.token, nil
	}
	body, err := i.ask(ctx, "instance/service-accounts/default/token")
	if err != nil {
		return "", err
	}
	var answer struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || answer.AccessToken == "" {
		return "", fmt.Errorf("the service's own identity answered without an access")
	}
	i.token, i.ends = answer.AccessToken, now().Add(time.Duration(answer.ExpiresIn)*time.Second)
	return i.token, nil
}

// Project returns the box the service runs in.
func (i *Identity) Project(ctx context.Context) (string, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.project != "" {
		return i.project, nil
	}
	body, err := i.ask(ctx, "project/project-id")
	if err != nil {
		return "", err
	}
	i.project = strings.TrimSpace(string(body))
	return i.project, nil
}

// Do sends a request as the service itself and returns the answer's status
// and body.
func (i *Identity) Do(ctx context.Context, method, url string, body any) (int, []byte, error) {
	token, err := i.Token(ctx)
	if err != nil {
		return 0, nil, err
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = strings.NewReader(string(raw))
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	return res.StatusCode, answer, err
}

// Said returns the vendor's own words about an error, shortened; never
// the request.
func Said(body []byte) string {
	var answer struct {
		Error struct {
			Status  string `json:"status"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &answer) == nil && answer.Error.Status != "" {
		msg := answer.Error.Message
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return answer.Error.Status + ": " + msg
	}
	return ""
}
