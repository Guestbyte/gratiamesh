package chatmedia

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseAssistantCompletion_OpenRouterImages(t *testing.T) {
	body := []byte(`{
		"choices":[{"message":{
			"role":"assistant",
			"content":"Aquí tienes tu imagen.",
			"images":[{"type":"image_url","image_url":{"url":"data:image/png;base64,abc"}}]
		}}],
		"usage":{"completion_tokens_details":{"image_tokens":100}}
	}`)
	p := ParseAssistantCompletion(body)
	require.Equal(t, "Aquí tienes tu imagen.", p.Text)
	require.Equal(t, []string{"data:image/png;base64,abc"}, p.ImageURLs)
	assert.Equal(t, int32(100), p.ImageToken)
	assert.False(t, p.NeedsDirectUpstreamImages("openrouter"))
}

func TestParseAssistantCompletion_BifrostStrippedImages(t *testing.T) {
	body := []byte(`{
		"choices":[{"message":{"role":"assistant","content":"Texto sin imagen."}}],
		"usage":{"completion_tokens_details":{"image_tokens":1290}}
	}`)
	p := ParseAssistantCompletion(body)
	assert.Equal(t, "Texto sin imagen.", p.Text)
	assert.Empty(t, p.ImageURLs)
	assert.True(t, p.NeedsDirectUpstreamImages("openrouter"))
	assert.False(t, p.NeedsDirectUpstreamImages("openai"))
}

func TestParseAssistantCompletion_MultimodalContentArray(t *testing.T) {
	body := []byte(`{
		"choices":[{"message":{"role":"assistant","content":[
			{"type":"text","text":"Hola"},
			{"type":"image_url","image_url":{"url":"data:image/jpeg;base64,xyz"}}
		]}}]
	}`)
	p := ParseAssistantCompletion(body)
	assert.Equal(t, "Hola", p.Text)
	require.Equal(t, []string{"data:image/jpeg;base64,xyz"}, p.ImageURLs)
}
