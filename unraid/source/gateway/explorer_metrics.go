// SPDX-License-Identifier: Apache-2.0
package main

import (
	"cmp"
	"encoding/json"
	"reflect"
	"strings"
)

type requestDiagnostics struct {
	RequestedModel    string         `json:"requestedModel,omitempty"`
	ActualModel       string         `json:"actualModel,omitempty"`
	ActualModelSource string         `json:"actualModelSource,omitempty"`
	ContextCapacity   int            `json:"contextCapacity,omitempty"`
	ContextSource     string         `json:"contextSource,omitempty"`
	QueueWait         *float64       `json:"queueWait,omitempty"`
	QueueSource       string         `json:"queueSource,omitempty"`
	RouteReason       string         `json:"routeReason,omitempty"`
	Attempts          []routeAttempt `json:"attempts,omitempty"`
	ErrorDetail       string         `json:"errorDetail,omitempty"`
	reportedDuration  *float64
}

type routeAttempt struct {
	Worker         string   `json:"worker"`
	Status         string   `json:"status"`
	Error          string   `json:"error,omitempty"`
	Duration       *float64 `json:"duration,omitempty"`
	DurationSource string   `json:"durationSource,omitempty"`
	Reason         string   `json:"reason,omitempty"`
}

// Diagnostic fields must not turn an otherwise valid response into a failure.
// Decode separately from observation's required fields, never from prompt text.
func (d *requestDiagnostics) reported(model, settings, queue json.RawMessage) {
	if d.ActualModelSource != "response.model" && len(model) > 0 {
		var name string
		if json.Unmarshal(model, &name) == nil {
			if label := explorerLabel(name, 512); label != "" {
				d.ActualModel, d.ActualModelSource = label, "response.model"
			}
		}
	}
	if len(settings) > 0 {
		var v struct {
			Context int `json:"n_ctx"`
		}
		if json.Unmarshal(settings, &v) == nil && v.Context > 0 {
			d.ContextCapacity, d.ContextSource = v.Context, "generation_settings.n_ctx"
		}
	}
	if len(queue) > 0 {
		var seconds *float64
		if json.Unmarshal(queue, &seconds) == nil && seconds != nil && *seconds >= 0 {
			d.QueueWait, d.QueueSource = seconds, "usage.queue_time"
		}
	}
}

func (d *requestDiagnostics) timing(raw json.RawMessage) {
	var t struct {
		Queue *float64 `json:"queue_ms"`
		Total float64  `json:"total_ms"`
	}
	if json.Unmarshal(raw, &t) != nil {
		return
	}
	if t.Queue != nil && *t.Queue >= 0 {
		seconds := *t.Queue / 1000
		d.QueueWait, d.QueueSource = &seconds, "timings.queue_ms"
	}
	if t.Total > 0 {
		seconds := t.Total / 1000
		d.reportedDuration = &seconds
	}
}

func (r *explorerRecord) finishDiagnostics() {
	// Gateway classifications only, never the upstream message.
	if !r.OK {
		r.ErrorDetail = r.Status
	}
	var reasons []string
	if r.Target != "" {
		reasons = append(reasons, "worker requested")
	} else if r.Route != "" {
		reasons = append(reasons, "catalog route")
	}
	if r.Affinity {
		reasons = append(reasons, "affinity match")
	}
	if r.Retries > 0 || len(r.Retried) > 0 {
		reasons = append(reasons, "failover")
	}
	if len(reasons) == 0 && r.Worker != "" {
		reasons = append(reasons, "facade selection")
	}
	r.RouteReason = strings.Join(reasons, ", ")
	for _, worker := range r.Retried {
		if worker != "" {
			r.Attempts = append(r.Attempts, routeAttempt{Worker: worker, Status: "Retried", Reason: "facade retry"})
		}
	}
	if r.Worker != "" {
		// Wall time includes upload, queueing and previous attempts. Never assign it to one worker.
		a := routeAttempt{Worker: r.Worker, Status: r.Status, Error: r.ErrorDetail, Reason: r.RouteReason, Duration: r.reportedDuration}
		if a.Duration != nil {
			a.DurationSource = "timings.total_ms"
		}
		r.Attempts = append(r.Attempts, a)
	}
}

// Older records only have the display client. Resolve the optional identity
// once, not by serializing the entire history under the index lock.
var identityField = func() []int {
	t := reflect.TypeOf(explorerRecord{})
	for _, f := range reflect.VisibleFields(t) {
		if strings.Split(f.Tag.Get("json"), ",")[0] == "clientId" && f.Type.Kind() == reflect.String {
			return f.Index
		}
	}
	return nil
}()

func (r *explorerRecord) historyIdentity() string {
	if identityField != nil {
		if id, err := reflect.ValueOf(r).Elem().FieldByIndexErr(identityField); err == nil && id.String() != "" {
			return id.String()
		}
	}
	return r.Client
}
func (q explorerQuery) matches(r *explorerRecord) bool {
	if r.At < q.Since || q.Trace != "" && r.Trace != q.Trace || !strings.Contains(r.Client, q.Client) || q.ClientID != "" && q.ClientID != r.historyIdentity() || q.Worker != "" && q.Worker != r.Worker {
		return false
	}
	if q.Model != "" && !strings.Contains(r.Model, q.Model) && !strings.Contains(r.RequestedModel, q.Model) && !strings.Contains(r.ActualModel, q.Model) {
		return false
	}
	switch q.Status {
	case "error":
		return !r.OK
	case "ok":
		return r.OK
	case "incomplete":
		return r.Incomplete
	}
	return true
}
func (q explorerQuery) less(a, b *explorerRecord) bool {
	var n int
	switch q.Sort {
	case "client":
		n = cmp.Compare(a.Client, b.Client)
	case "worker":
		n = cmp.Compare(a.Worker, b.Worker)
	case "input":
		n = cmp.Compare(a.Input, b.Input)
	case "output":
		n = cmp.Compare(a.Output, b.Output)
	case "decode":
		n = cmp.Compare(a.Decode, b.Decode)
	case "duration":
		n = cmp.Compare(a.Duration, b.Duration)
	case "status":
		n = cmp.Compare(a.Status, b.Status)
	}
	if n == 0 {
		n = cmp.Or(cmp.Compare(a.At, b.At), cmp.Compare(a.Started, b.Started), cmp.Compare(a.ID, b.ID))
	}
	if q.Order == "asc" {
		return n < 0
	}
	return n > 0
}
