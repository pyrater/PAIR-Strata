// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"strings"
)

type modelCap struct {
	NativeContext                                               int
	Testable, Series                                            bool
	Advertised, Unsupported, Passed, Failed, Saved              int
	Engine, Model                                               string
	Video, Vision, Tools, JSON, Audio, Thinking, Context, Slots int
}

func (c modelCap) canTest(key string) bool {
	if !c.Testable {
		return false
	}
	switch key {
	case "Series":
		return c.Series && (c.canTest("Vision") || c.canTest("Tools") || c.canTest("Thinking") || c.canTest("Video") || c.canTest("JSON") || c.canTest("Audio"))
	case "Vision":
		return c.Vision >= 0 && c.Unsupported&1 == 0
	case "Tools":
		return c.Tools >= 0 && c.Unsupported&2 == 0
	case "Thinking":
		return c.Thinking >= 0 && c.Unsupported&4 == 0
	case "Video":
		return c.Video >= 0 && c.Unsupported&8 == 0
	case "JSON":
		return c.JSON >= 0 && c.Unsupported&16 == 0
	case "Audio":
		return c.Audio == 1 && c.Unsupported&32 == 0
	}
	return false
}

type memo struct {
	Caps  []modelCap
	Until int64
}

type demands struct {
	model, engine, pin                                    string
	vision, video, tools, audio, schema, thinking, stream bool
	tokens                                                int
}

func classify(model, target, engine string, b []byte) demands {
	d := demands{model: model, engine: engine}
	if target != "" {
		d.engine, d.pin, _ = strings.Cut(target, ":")
	} else if engine == "strata" {
		d.engine = "dual"
	}
	var v map[string]any
	if json.Unmarshal(b, &v) != nil {
		return d
	}
	d.stream, _ = v["stream"].(bool)
	for _, key := range []string{"tools", "functions"} {
		ls, _ := v[key].([]any)
		if len(ls) > 0 && v["tool_choice"] != "none" && v["function_call"] != "none" {
			d.tools = true
		}
	}
	format, _ := v["response_format"].(map[string]any)
	d.schema = format["type"] == "json_schema" || format["type"] == "json_object"
	if effort, ok := v["reasoning_effort"].(string); ok && effort != "" && effort != "off" && effort != "none" && effort != "default" {
		d.thinking = true
	}
	if v["enable_thinking"] == true {
		d.thinking = true
	}
	// Count text and schema bytes, never the base64 image/audio data. Context
	// estimates are advisory for small prompts on legacy workers.
	size := 0
	for _, key := range []string{"tools", "functions", "response_format", "prompt", "instructions"} {
		if v[key] != nil {
			raw, _ := json.Marshal(v[key])
			size += len(raw)
		}
	}
	var walk func(any)
	walk = func(x any) {
		switch a := x.(type) {
		case string:
			size += len(a)
		case []any:
			for _, y := range a {
				walk(y)
			}
		case map[string]any:
			size += 16
			switch a["type"] {
			case "image_url", "input_image", "image":
				d.vision = true
			case "video_url", "input_video", "video":
				d.video = true
			case "input_audio", "audio", "audio_url":
				d.audio = true
			}
			if a["video_url"] != nil || a["video"] != nil || a["videos"] != nil || a["input_video"] != nil {
				d.video = true
			}
			if a["image_url"] != nil || a["images"] != nil {
				d.vision = true
			}
			if a["input_audio"] != nil || a["audio"] != nil {
				d.audio = true
			}
			walk(a["content"])
			walk(a["text"])
			if a["tool_calls"] != nil {
				raw, _ := json.Marshal(a["tool_calls"])
				size += len(raw)
			}
		}
	}
	walk(v["messages"])
	walk(v["input"])
	if v["video_url"] != nil || v["videos"] != nil || v["input_video"] != nil || v["video"] != nil {
		d.video = true
	}
	d.tokens = (size + 2) / 3
	if d.vision {
		d.tokens += 1024
	}
	for _, k := range []string{"max_completion_tokens", "max_tokens", "max_output_tokens"} {
		if n, ok := v[k].(float64); ok && n > 0 {
			d.tokens += int(min(n, 1e9))
			break
		}
	}
	return d
}
func (d demands) label() string {
	var x []string
	for i, b := range []bool{d.vision, d.video, d.tools, d.audio, d.schema, d.thinking, d.tokens > 8192} {
		if b {
			x = append(x, []string{"vision", "video", "tools", "audio", "structured output", "thinking", "long context"}[i])
		}
	}
	if len(x) == 0 {
		return "text"
	}
	return strings.Join(x, " + ")
}
func (d demands) scope(id, engine string) bool {
	return (d.pin == "" || id == d.pin) && (d.engine == "auto" || d.engine == engine || d.engine == "dual" && (engine == "strata" || engine == "basalt"))
}
func (d demands) fits(c modelCap) bool {
	return (!d.video || c.Video == 1) && (!d.vision || c.Vision == 1) && (!d.tools || c.Tools == 1) && (!d.audio || c.Audio == 1) && (!d.schema || c.JSON == 1) && (!d.thinking || c.Thinking == 1) && (c.Context >= d.tokens || c.Context == 0 && d.tokens <= 8192)
}

type queuePolicy struct {
	Enabled, Queue, Preserve, Keepalive bool
	Seconds, Limit                      int
}

type waiting struct {
	ID, Model, Need                       string
	Since                                 int64
	Position, Seconds, Compatible, Paused int
	Wake                                  []string
}

func defaultTasks() queuePolicy { return queuePolicy{true, true, true, true, 600, 50} }
func (q queuePolicy) valid() bool {
	return q.Seconds >= 1 && q.Seconds <= 3600 && q.Limit >= 1 && q.Limit <= 200
}

// Only scalar settings for the worker's existing local preset. Zero means keep.
type presetOptions struct {
	Revision, Vision, Status string
	Context, Running         int
}

func (p presetOptions) valid() bool {
	if len(p.Revision) != 64 || (p.Context != 0 && (p.Context < 1024 || p.Context > 1048576)) || p.Running < 0 || p.Running > 64 {
		return false
	}
	for _, r := range p.Revision {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	switch p.Vision {
	case "keep", "dynamic", "cpu", "0", "off":
		return true
	}
	return false
}
