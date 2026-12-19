// Package web makes upkg's HTTP requests: each names upkg in its user
// agent, and a body is read only when the server answers 200 OK.
package web

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// UserAgent names upkg to the services it asks, with a link to its source.
const UserAgent = "upkg (https://github.com/sobh/upkg)"

// Clients for questions, and for downloads.
var (
	Quick = &http.Client{Timeout: 30 * time.Second}
	Slow  = &http.Client{Timeout: 5 * time.Minute}
)

// ErrNotModified is a 304 answer to a request with If-None-Match.
var ErrNotModified = errors.New("not modified")

// Request sends a GET request as upkg, with headers as name and value
// pairs, and returns the answer whatever its status.
func Request(client *http.Client, address string, header ...string) (*http.Response, error) {
	request, err := http.NewRequest("GET", address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", UserAgent)
	for i := 0; i+1 < len(header); i += 2 {
		if header[i+1] != "" {
			request.Header.Set(header[i], header[i+1])
		}
	}
	return client.Do(request)
}

// Open returns the body and headers of a 200 OK answer; the caller closes
// the body.
func Open(client *http.Client, address string, header ...string) (io.ReadCloser, http.Header, error) {
	response, err := Request(client, address, header...)
	if err != nil {
		return nil, nil, err
	}
	switch response.StatusCode {
	case http.StatusOK:
		return response.Body, response.Header, nil
	case http.StatusNotModified:
		response.Body.Close()
		return nil, nil, ErrNotModified
	}
	response.Body.Close()
	return nil, nil, fmt.Errorf("%s: %s", address, response.Status)
}

// Read returns the body of a 200 OK answer.
func Read(client *http.Client, address string) ([]byte, error) {
	body, _, err := Open(client, address)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	return io.ReadAll(body)
}

// JSON decodes the body of a 200 OK answer.
func JSON(client *http.Client, address string, into any) error {
	body, _, err := Open(client, address)
	if err != nil {
		return err
	}
	defer body.Close()
	return json.NewDecoder(body).Decode(into)
}

// Gunzip reads a body that may be gzip-compressed, or was decompressed by
// the transport already.
func Gunzip(body io.Reader) (io.Reader, error) {
	buffered := bufio.NewReader(body)
	if magic, err := buffered.Peek(2); err == nil && magic[0] == 0x1f && magic[1] == 0x8b {
		return gzip.NewReader(buffered)
	}
	return buffered, nil
}
