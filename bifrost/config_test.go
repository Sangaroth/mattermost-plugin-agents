// Copyright (c) 2023-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package bifrost

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost-plugin-agents/llm"
)

func TestSupportsNativeTools(t *testing.T) {
	tests := []struct {
		serviceType string
		want        bool
	}{
		{llm.ServiceTypeOpenAI, true},
		{llm.ServiceTypeOpenAICompatible, true},
		{llm.ServiceTypeAzure, true},
		{llm.ServiceTypeAnthropic, true},
		{llm.ServiceTypeGemini, true},
		{llm.ServiceTypeVertex, true},
		// [ariadna-fork] DeepSeek maps to the OpenAI provider but never supports the
		// Responses API, so it must not be treated as native-tool capable.
		{llm.ServiceTypeDeepSeek, false},
		{llm.ServiceTypeBedrock, false},
		{llm.ServiceTypeCohere, false},
		{llm.ServiceTypeMistral, false},
		{llm.ServiceTypeScale, false},
		{"unknown", false},
	}
	for _, tt := range tests {
		t.Run(tt.serviceType, func(t *testing.T) {
			assert.Equal(t, tt.want, supportsNativeTools(tt.serviceType))
			assert.Equal(t, tt.want, SupportsNativeTools(tt.serviceType))
		})
	}
}

func TestFilterNativeToolsForServiceType(t *testing.T) {
	tools := []string{"web_search"}

	tests := []struct {
		name        string
		serviceType string
		tools       []string
		want        []string
	}{
		{"OpenAI keeps tools", llm.ServiceTypeOpenAI, tools, tools},
		{"Anthropic keeps tools", llm.ServiceTypeAnthropic, tools, tools},
		{"Gemini keeps tools", llm.ServiceTypeGemini, tools, tools},
		{"Vertex keeps tools", llm.ServiceTypeVertex, tools, tools},
		{"Bedrock drops tools", llm.ServiceTypeBedrock, tools, []string{}},
		{"Cohere drops tools", llm.ServiceTypeCohere, tools, []string{}},
		{"Mistral drops tools", llm.ServiceTypeMistral, tools, []string{}},
		// [ariadna-fork] A web_search toggle persisted from a prior OpenAI service must
		// be stripped once the agent is switched to DeepSeek, otherwise the request is
		// forced onto /v1/responses and 404s.
		{"DeepSeek drops tools", llm.ServiceTypeDeepSeek, tools, []string{}},
		{"nil tools stay nil", llm.ServiceTypeOpenAI, nil, nil},
		{"empty tools stay empty", llm.ServiceTypeOpenAI, []string{}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := filterNativeToolsForServiceType(tt.serviceType, tt.tools)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestNewFromServiceConfigOpenAIForcesResponsesAPI(t *testing.T) {
	tests := []struct {
		name                string
		serviceType         string
		useResponsesAPI     bool
		wantUseResponsesAPI bool
	}{
		{"OpenAI direct always uses Responses API", llm.ServiceTypeOpenAI, false, true},
		{"OpenAI direct with flag true", llm.ServiceTypeOpenAI, true, true},
		{"OpenAI Compatible respects flag false", llm.ServiceTypeOpenAICompatible, false, false},
		{"OpenAI Compatible respects flag true", llm.ServiceTypeOpenAICompatible, true, true},
		{"Anthropic respects flag false", llm.ServiceTypeAnthropic, false, false},
		// [ariadna-fork] DeepSeek never uses the Responses API, even if a stale
		// UseResponsesAPI flag was carried over from a previous OpenAI service.
		{"DeepSeek never uses Responses API", llm.ServiceTypeDeepSeek, false, false},
		{"DeepSeek ignores stale Responses flag", llm.ServiceTypeDeepSeek, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := llm.ServiceConfig{
				ID:              "test",
				Type:            tt.serviceType,
				APIKey:          "key",
				APIURL:          "http://localhost",
				Region:          "us-east-1",
				UseResponsesAPI: tt.useResponsesAPI,
			}
			bot := llm.BotConfig{
				EnabledNativeTools: []string{"web_search"},
			}
			llmInstance, err := NewFromServiceConfig(service, bot)
			require.NoError(t, err)
			assert.Equal(t, tt.wantUseResponsesAPI, llmInstance.useResponsesAPI)
		})
	}
}

func TestNewFromServiceConfigFiltersNativeTools(t *testing.T) {
	tests := []struct {
		name        string
		serviceType string
		wantTools   bool
	}{
		{"OpenAI keeps native tools", llm.ServiceTypeOpenAI, true},
		{"Anthropic keeps native tools", llm.ServiceTypeAnthropic, true},
		{"Gemini keeps native tools", llm.ServiceTypeGemini, true},
		{"Vertex keeps native tools", llm.ServiceTypeVertex, true},
		{"Bedrock drops native tools", llm.ServiceTypeBedrock, false},
		{"Cohere drops native tools", llm.ServiceTypeCohere, false},
		{"Mistral drops native tools", llm.ServiceTypeMistral, false},
		{"DeepSeek drops native tools", llm.ServiceTypeDeepSeek, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := llm.ServiceConfig{
				ID:              "test",
				Type:            tt.serviceType,
				APIKey:          "key",
				APIURL:          "http://localhost",
				Region:          "us-east-1",
				VertexProjectID: "my-project",
			}
			bot := llm.BotConfig{
				EnabledNativeTools: []string{"web_search"},
			}
			llmInstance, err := NewFromServiceConfig(service, bot)
			require.NoError(t, err)
			if tt.wantTools {
				assert.Equal(t, []string{"web_search"}, llmInstance.enabledNativeTools)
			} else {
				assert.Equal(t, []string{}, llmInstance.enabledNativeTools)
			}
		})
	}
}

// [ariadna-fork] DeepSeek is a preset over the OpenAI provider: its base URL is
// defaulted when the admin leaves it blank, and a custom URL is respected.
func TestResolveBaseURL(t *testing.T) {
	tests := []struct {
		name        string
		serviceType string
		apiURL      string
		want        string
	}{
		{"DeepSeek blank gets default", llm.ServiceTypeDeepSeek, "", "https://api.deepseek.com"},
		{"DeepSeek custom URL respected", llm.ServiceTypeDeepSeek, "https://proxy.internal/ds", "https://proxy.internal/ds"},
		{"DeepSeek trailing /v1 stripped", llm.ServiceTypeDeepSeek, "https://api.deepseek.com/v1", "https://api.deepseek.com"},
		{"OpenAICompatible blank stays blank", llm.ServiceTypeOpenAICompatible, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider, err := MapServiceTypeToProvider(tt.serviceType)
			require.NoError(t, err)
			assert.Equal(t, tt.want, resolveBaseURL(provider, tt.serviceType, tt.apiURL))
		})
	}
}
