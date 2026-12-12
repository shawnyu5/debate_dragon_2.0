package models

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/bwmarrin/discordgo"
	"github.com/charmbracelet/log"
	"github.com/ollama/ollama/api"
	"github.com/shawnyu5/debate_dragon_2.0/db"
)

// SavedMessage represents the hydrated message structure saved in the Database
type SavedMessage struct {
	ID          string                         `json:"id"`
	Content     string                         `json:"content"`
	AuthorID    string                         `json:"author_id"`
	MessageID   string                         `json:"message_id"`
	Attachments []*discordgo.MessageAttachment `json:"attachments,omitempty"`
}

// DBMessageToSavedMessage converts a `db.Message` to a `SavedMessage`
func DBMessageToSavedMessage(dbMsg db.Message) (*SavedMessage, error) {
	var richDTO SavedMessage
	err := json.Unmarshal(dbMsg.Metadata, &richDTO)
	if err != nil {
		return nil, fmt.Errorf("failed to deserialize message metadata: %w", err)
	}

	richDTO.AuthorID = dbMsg.AuthorID
	return &richDTO, nil

}

// DBMessageToOllamaMessage converts a DB message to ollama message, for passing a message to Ollama as context
func DBMessageToOllamaMessage(dbMsg db.Message) api.Message {
	hydratedMessage, err := DBMessageToSavedMessage(dbMsg)
	if err != nil {
		log.Fatalf("failed to hydrate db message: %s", err)
	}
	log.Debugf("Hydrated message: %+v", hydratedMessage)

	return api.Message{
		Role:    "user",
		Content: fmt.Sprintf("<%s>: %s", hydratedMessage.AuthorID, hydratedMessage.Content),
	}

}

// DBMessagesToString converts a list of DB messages to a string
func DBMessagesToString(dbMessages []db.Message) string {
	var b strings.Builder

	// ensure the latest message comes first
	slices.Reverse(dbMessages)
	for _, dbMessage := range dbMessages {
		message, _ := DBMessageToSavedMessage(dbMessage)
		fmt.Fprintf(&b, "<%s>: %s\n", message.AuthorID, message.Content)
	}

	return b.String()
}
