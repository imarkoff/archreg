//go:build !js

package app

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"time"
)

type httpStatusError struct {
	URL    string
	Status int
}

func (e httpStatusError) Error() string {
	return fmt.Sprintf("%s: HTTP %d", e.URL, e.Status)
}

var httpClient = &http.Client{Timeout: 30 * time.Second}

func httpGet(u string) ([]byte, error) {
	resp, err := httpClient.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, httpStatusError{URL: u, Status: resp.StatusCode}
	}
	return io.ReadAll(resp.Body)
}

func httpPost(u, contentType string, body []byte) ([]byte, error) {
	resp, err := httpClient.Post(u, contentType, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, httpStatusError{URL: u, Status: resp.StatusCode}
	}
	return io.ReadAll(resp.Body)
}
