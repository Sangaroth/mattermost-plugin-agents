// Copyright (c) 2023-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package llm

const (
	ServiceTypeOpenAI           = "openai"
	ServiceTypeOpenAICompatible = "openaicompatible"
	ServiceTypeAzure            = "azure"
	ServiceTypeAnthropic        = "anthropic"
	ServiceTypeCohere           = "cohere"
	ServiceTypeBedrock          = "bedrock"
	ServiceTypeMistral          = "mistral"
	ServiceTypeScale            = "scale"
	ServiceTypeGemini           = "gemini"
	ServiceTypeVertex           = "vertex"
	// [ariadna-fork] DeepSeek is OpenAI-compatible; served via the OpenAI provider
	// with a preset base URL (https://api.deepseek.com).
	ServiceTypeDeepSeek = "deepseek"
)
