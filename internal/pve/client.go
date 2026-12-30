package pve

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	base   string
	token  string
	client *http.Client
}

type Data struct {
	Data []map[string]any `json:"data"`
}

type ObjectData struct {
	Data map[string]any `json:"data"`
}

func NewClient(baseURL, apiToken string, insecureSkipVerify bool, timeout time.Duration) *Client {
	transport := &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 8 * time.Second}).DialContext,
		TLSHandshakeTimeout:   8 * time.Second,
		ResponseHeaderTimeout: timeout,
		MaxIdleConns:          8,
		IdleConnTimeout:       30 * time.Second,
	}
	if insecureSkipVerify {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	return &Client{
		base:   strings.TrimRight(baseURL, "/") + "/api2/json",
		token:  strings.TrimSpace(apiToken),
		client: &http.Client{Transport: transport, Timeout: timeout},
	}
}

func (c *Client) get(path string, out any) error {
	req, err := http.NewRequest("GET", c.base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "PVEAPIToken="+c.token)
	res, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		return fmt.Errorf("pve api %s returned %d: %s", path, res.StatusCode, strings.TrimSpace(string(body[:min(len(body), 200)])))
	}
	return json.Unmarshal(body, out)
}

func (c *Client) List(path string) ([]map[string]any, error) {
	var d Data
	if err := c.get(path, &d); err != nil {
		return nil, err
	}
	return d.Data, nil
}

func (c *Client) Object(path string) (map[string]any, error) {
	var d ObjectData
	if err := c.get(path, &d); err != nil {
		return nil, err
	}
	return d.Data, nil
}

func (c *Client) Nodes() ([]map[string]any, error) {
	return c.List("/nodes")
}

func (c *Client) Guests(node, kind string) ([]map[string]any, error) {
	return c.List("/nodes/" + url.PathEscape(node) + "/" + kind)
}

func (c *Client) Storage(node string) ([]map[string]any, error) {
	return c.List("/nodes/" + url.PathEscape(node) + "/storage")
}

func (c *Client) BackupJobs() ([]map[string]any, error) {
	return c.List("/cluster/backup")
}

func (c *Client) StorageContent(node, storage string) ([]map[string]any, error) {
	return c.List("/nodes/" + url.PathEscape(node) + "/storage/" + url.PathEscape(storage) + "/content")
}

func Str(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func Float(v any) (float64, bool) {
	f, ok := v.(float64)
	return f, ok
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
