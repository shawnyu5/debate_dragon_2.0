package tools

import "github.com/ollama/ollama/api"

// ChatContextTool get context for the current conversation
func ChatContextTool() api.Tool {
	properties := api.NewToolPropertiesMap()
	properties.Set("guildID", api.ToolProperty{
		Type: api.PropertyType{
			"string",
		},
		Description: "The guild ID to get chat context for",
	})

	properties.Set("channelID", api.ToolProperty{
		Type:        api.PropertyType{"string"},
		Description: "The channel ID to get conversation context for",
	})

	return api.Tool{
		Type: "function",
		Function: api.ToolFunction{
			Name:        "chat_context",
			Description: "Get context around the current conversation",
			Parameters: api.ToolFunctionParameters{
				Type:       "object",
				Required:   []string{"guildID", "channelID"},
				Properties: properties,
			},
		},
	}
}
