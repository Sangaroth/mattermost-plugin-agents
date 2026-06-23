// Copyright (c) 2023-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package bifrost

import (
	"strings"
	"testing"
)

// feedChunks runs the filter over a sequence of content deltas and returns the
// concatenated text and reasoning, mirroring how streamChat consumes feed/flush.
func feedChunks(chunks []string) (text, reasoning string) {
	var f thinkFilter
	var tb, rb strings.Builder
	for _, c := range chunks {
		t, r := f.feed(c)
		tb.WriteString(t)
		rb.WriteString(r)
	}
	t, r := f.flush()
	tb.WriteString(t)
	rb.WriteString(r)
	return tb.String(), rb.String()
}

func TestThinkFilter(t *testing.T) {
	tests := []struct {
		name          string
		chunks        []string
		wantText      string
		wantReasoning string
	}{
		{
			name:          "no think block passes through as text",
			chunks:        []string{"hello world"},
			wantText:      "hello world",
			wantReasoning: "",
		},
		{
			name:          "leading think block routed to reasoning",
			chunks:        []string{"<think>reasoning here</think>answer"},
			wantText:      "answer",
			wantReasoning: "reasoning here",
		},
		{
			name:          "leading whitespace before think block",
			chunks:        []string{"\n  <think>why</think>final"},
			wantText:      "final",
			wantReasoning: "why",
		},
		{
			name:          "open tag split across chunks",
			chunks:        []string{"<thi", "nk>secret</think>visible"},
			wantText:      "visible",
			wantReasoning: "secret",
		},
		{
			name:          "close tag split across chunks",
			chunks:        []string{"<think>part1", "part2</thi", "nk>body"},
			wantText:      "body",
			wantReasoning: "part1part2",
		},
		{
			name:          "reasoning streamed across many chunks",
			chunks:        []string{"<think>", "a", "b", "c", "</think>", "out"},
			wantText:      "out",
			wantReasoning: "abc",
		},
		{
			name:          "mid-answer think tag is preserved as text",
			chunks:        []string{"I use a <think> tag to reason"},
			wantText:      "I use a <think> tag to reason",
			wantReasoning: "",
		},
		{
			name:          "unterminated think block flushed as reasoning",
			chunks:        []string{"<think>never closed"},
			wantText:      "",
			wantReasoning: "never closed",
		},
		{
			name:          "empty think block then text",
			chunks:        []string{"<think></think>just text"},
			wantText:      "just text",
			wantReasoning: "",
		},
		{
			name:          "text starting with less-than but not think",
			chunks:        []string{"<div>html-ish</div>"},
			wantText:      "<div>html-ish</div>",
			wantReasoning: "",
		},
		{
			name:          "dangling partial open tag flushed as text",
			chunks:        []string{"<thi"},
			wantText:      "<thi",
			wantReasoning: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotText, gotReasoning := feedChunks(tt.chunks)
			if gotText != tt.wantText {
				t.Errorf("text = %q, want %q", gotText, tt.wantText)
			}
			if gotReasoning != tt.wantReasoning {
				t.Errorf("reasoning = %q, want %q", gotReasoning, tt.wantReasoning)
			}
		})
	}
}
