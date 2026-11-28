package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/qdxiao/ddk/internal/eventlog"
	"github.com/qdxiao/ddk/internal/model"
)

type Client struct {
	http *http.Client
}

func NewClient(socketPath string) *Client {
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "unix", socketPath)
	}}
	return &Client{http: &http.Client{Transport: transport, Timeout: 4 * time.Second}}
}

func (c *Client) Snapshot(ctx context.Context) (model.MeshSnapshot, error) {
	var snapshot model.MeshSnapshot
	if err := c.get(ctx, "/v1/snapshot", &snapshot); err != nil {
		return model.MeshSnapshot{}, err
	}
	return snapshot, nil
}

func (c *Client) Events(ctx context.Context, query eventlog.Query) ([]model.Event, error) {
	values := url.Values{}
	values.Set("after", strconv.FormatInt(query.AfterSequence, 10))
	values.Set("before", strconv.FormatInt(query.BeforeSequence, 10))
	values.Set("limit", strconv.Itoa(query.Limit))
	values.Set("partition_id", query.PartitionID)
	values.Set("session_id", query.SessionID)
	values.Set("task_id", query.TaskID)
	if query.Descending {
		values.Set("order", "desc")
	}
	var response struct {
		Events []model.Event `json:"events"`
	}
	if err := c.get(ctx, "/v1/events?"+values.Encode(), &response); err != nil {
		return nil, err
	}
	return response.Events, nil
}

func (c *Client) get(ctx context.Context, path string, target any) error {
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://ddk.local"+path, nil)
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("ddk core returned %s", response.Status)
	}
	return json.NewDecoder(response.Body).Decode(target)
}
