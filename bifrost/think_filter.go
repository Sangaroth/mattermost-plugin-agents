// Copyright (c) 2023-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package bifrost

import "strings"

// [ariadna-fork] Some reasoning models (notably DeepSeek surfaced via Bifrost)
// emit their chain-of-thought as an inline <think>...</think> block at the start
// of the *content* stream instead of using the dedicated reasoning field. Without
// handling, those tags render verbatim in the post body. thinkFilter splits such a
// stream into text and reasoning parts so the reasoning is routed to the existing
// reasoning buffer (and the "Thinking" UI) rather than the message body.
//
// Only a single LEADING block is treated as reasoning: if the response begins with
// (optionally whitespace then) "<think>", everything up to the matching "</think>"
// is reasoning and the rest is text. If the response starts with anything else, all
// content is passed through as text untouched — so a literal "<think>" written mid
// answer (e.g. when the bot explains this very feature) is preserved.
//
// The filter is robust to tags and content being split across stream chunks.

const (
	thinkOpenTag  = "<think>"
	thinkCloseTag = "</think>"
)

type thinkState int

const (
	thinkSeeking     thinkState = iota // at the start, deciding whether a leading <think> block exists
	thinkInside                        // inside the leading block, routing to reasoning
	thinkPassthrough                   // past any leading block, everything is text
)

type thinkFilter struct {
	state   thinkState
	pending string // buffered bytes that might be (part of) a tag, held until resolvable
}

// feed processes one content delta, returning the text to emit and the reasoning
// to emit for this delta (either may be empty).
func (f *thinkFilter) feed(s string) (text, reasoning string) {
	buf := f.pending + s
	f.pending = ""
	var tb, rb strings.Builder

	for len(buf) > 0 {
		switch f.state {
		case thinkSeeking:
			trimmed := strings.TrimLeft(buf, " \t\r\n")
			lead := buf[:len(buf)-len(trimmed)]
			switch {
			case trimmed == "":
				// Only whitespace so far; hold it — a <think> may still follow.
				f.pending = buf
				buf = ""
			case strings.HasPrefix(trimmed, thinkOpenTag):
				// Leading think block: drop the leading whitespace and the tag.
				f.state = thinkInside
				buf = trimmed[len(thinkOpenTag):]
			case partialTailLen(trimmed, thinkOpenTag) == len(trimmed):
				// The whole non-whitespace remainder is a prefix of "<think>"; wait
				// for the next chunk to disambiguate.
				f.pending = buf
				buf = ""
			default:
				// Not a leading think block: emit everything as text from here on.
				tb.WriteString(lead)
				tb.WriteString(trimmed)
				f.state = thinkPassthrough
				buf = ""
			}
		case thinkInside:
			if i := strings.Index(buf, thinkCloseTag); i >= 0 {
				rb.WriteString(buf[:i])
				buf = buf[i+len(thinkCloseTag):]
				f.state = thinkPassthrough
			} else {
				keep := partialTailLen(buf, thinkCloseTag)
				rb.WriteString(buf[:len(buf)-keep])
				f.pending = buf[len(buf)-keep:]
				buf = ""
			}
		case thinkPassthrough:
			tb.WriteString(buf)
			buf = ""
		}
	}

	return tb.String(), rb.String()
}

// flush drains any buffered bytes at end of stream. A dangling buffer inside a
// think block is reasoning; anything else (leftover whitespace or a partial tag
// that never completed) is literal text.
func (f *thinkFilter) flush() (text, reasoning string) {
	if f.pending == "" {
		return "", ""
	}
	p := f.pending
	f.pending = ""
	if f.state == thinkInside {
		return "", p
	}
	return p, ""
}

// partialTailLen returns the length of the longest suffix of s that is a proper
// (non-empty, shorter-than-full) prefix of tag, so it can be held back until the
// next chunk. Returns 0 when no suffix of s is a prefix of tag.
func partialTailLen(s, tag string) int {
	max := len(tag) - 1
	if max > len(s) {
		max = len(s)
	}
	for n := max; n > 0; n-- {
		if strings.HasPrefix(tag, s[len(s)-n:]) {
			return n
		}
	}
	return 0
}
