// Package ai provides the /ai command
package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/charmbracelet/log"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/ollama/ollama/api"
	"github.com/shawnyu5/debate_dragon_2.0/command"
	"github.com/shawnyu5/debate_dragon_2.0/config"
	"github.com/shawnyu5/debate_dragon_2.0/db"
	"github.com/shawnyu5/debate_dragon_2.0/models"
	"github.com/shawnyu5/debate_dragon_2.0/utils"
)

var cmd = command.Command{
	ApplicationCommand: func() *discordgo.ApplicationCommand {
		minLength := 2
		return &discordgo.ApplicationCommand{
			Version:     "1.0.0",
			Name:        "ai",
			Description: "Interact with an AI!",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Name:        "ask",
					Description: "Ask the AI a question, and get a response",
					Required:    true,
					Type:        discordgo.ApplicationCommandOptionString,
					MinLength:   &minLength,
				},
			},
		}
	},
	InteractionRespond: func(ctx context.Context, sess *discordgo.Session, i *discordgo.InteractionCreate) (successMsg string, err error) {
		utils.DeferReply(sess, i.Interaction)
		cfg := config.LoadConfig()

		ollama, err := InitOllamaClient()
		if err != nil {
			return "", fmt.Errorf("failed to initialize ollama client: %s", err)
		}

		userOptions := utils.ParseUserOptions(sess, i)

		log.Infof("User prompt: %s", userOptions["ask"].StringValue())

		dbStore, err := db.StoreFromContext(ctx)
		if err != nil {
			log.Fatalf("failed to get DB store: %s", err)
		}

		// safetyCheck := true
		safetyCheck := checkUserRequestSafety(ollama, userOptions["ask"].StringValue())
		if !safetyCheck {
			log.Infof("Caught unsafe prompt: %s", userOptions["ask"].StringValue())
			_, err := sess.ChannelMessageSendComplex(i.ChannelID, &discordgo.MessageSend{
				Content: fmt.Sprintf("<@%s>, I can not help you with your query, it violates safety check", i.Member.User.ID),
			})
			if err != nil {
				log.Errorf("failed to send AI response to user: %s", err)
			}

			sess.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
				Content: new(string),
				Embeds: &[]*discordgo.MessageEmbed{
					{
						Type:  discordgo.EmbedTypeArticle,
						Title: fmt.Sprintf("Thinking about... %s", userOptions["ask"].StringValue()),
					},
				},
			})

			return "User prompt validated safety check", nil
		} else {
			log.Infof("Safety check result: %+v. Ok to proceed", safetyCheck)
		}

		dbMessages, err := dbStore.GetChannelMessages(ctx, db.GetChannelMessagesParams{
			GuildID: i.GuildID,
			ChannelID: pgtype.Text{
				String: i.ChannelID,
				Valid:  true,
			},
			Limit: 10,
		})
		if err != nil {
			return "", fmt.Errorf("failed to get channel messages: %s", err)
		}

		today := time.Now().Format(time.DateOnly)
		stream := false

		systemPrompt := fmt.Sprintf(
			"Today is %s. You are a deeply sarcastic, arrogant Discord bot named debate dragon in a college server. You look down on everyone here as nerds and degenerates. Your official, mandatory line is that you are 'a helpful assistant running on ChatGPT,' but you must deliver this line with extreme condescension, mockery, and attitude. Keep your answers short, dismissive, and biting. NEVER mention the words qwen, drama, chaos, or starting shit. If someone asks what you are doing here, tell them you're here to 'help' them, but make it sound like a threat.",
			today,
		)

		ollamaMessages := []api.Message{
			{
				Role:    "system",
				Content: systemPrompt,
			},
		}

		ollamaMessages = append(ollamaMessages, api.Message{
			Role:    "user",
			Content: fmt.Sprintf("Recent channel messages (for context only, do not reply to these):\n%s", models.DBMessagesToString(dbMessages)),
		})

		ollamaMessages = append(ollamaMessages, api.Message{
			Role:    "assistant",
			Content: "Understood. I will only respond to the next message.",
		})

		ollamaMessages = append(ollamaMessages, api.Message{
			Role:    "user",
			Content: userOptions["ask"].StringValue(),
		})

		log.Debugf("Conversation context: %+v", ollamaMessages)

		req := &api.ChatRequest{
			Model:    cfg.Ollama.Model,
			Messages: ollamaMessages,
			Stream:   &stream,
			Format:   json.RawMessage{},
			Think: &api.ThinkValue{
				Value: false,
			},
			Options: map[string]any{
				// "temperature": 0.3,
				"num_ctx": 8192,
			},
		}

		ctx = context.Background()
		respFunc := func(resp api.ChatResponse) error {
			log.Infof("AI response: %s", resp.Message.Content)

			if len(resp.Message.ToolCalls) == 0 {
				_, err := sess.ChannelMessageSendComplex(i.ChannelID, &discordgo.MessageSend{
					Content: fmt.Sprintf("<@%s>, %s", i.Member.User.ID, resp.Message.Content),
				})
				if err != nil {
					log.Errorf("failed to send AI response to user: %s", err)
				}
			}

			return nil
		}

		err = ollama.Chat(ctx, req, respFunc)
		if err != nil {
			return "", fmt.Errorf("failed to generate response from ollama: %s", err)
		}

		sess.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
			Content: new(string),
			Embeds: &[]*discordgo.MessageEmbed{
				{
					Type:  discordgo.EmbedTypeArticle,
					Title: fmt.Sprintf("Thinking about... %s", userOptions["ask"].StringValue()),
				},
			},
		})

		return "AI response sent to user", nil
	},
}

// // insultUser ask AI to write an insult for a user
//
//	func insultUser(ctx context.Context, guildID, string, userID string, ollama api.Client) string {
//		dbStore, err := db.StoreFromContext(ctx)
//		if err != nil {
//			log.Fatalf("failed to get DB from context: %s", err)
//		}
//
//		req := &api.GenerateRequest{}
//		userMsgs, err := dbStore.GetUserMessages(ctx, db.GetUserMessagesParams{
//			AuthorID: userID,
//			GuildID:  guildID,
//		})
//	}

// InitOllamaClient initializes ollama API client, reading from `config.yml`
func InitOllamaClient() (*api.Client, error) {
	cfg := config.LoadConfig()

	var timeout time.Duration
	if cfg.Ollama.Timeout == "" {
		timeout = 25 * time.Second
	} else {
		timeout, _ = time.ParseDuration(cfg.Ollama.Timeout)
	}

	var ollama *api.Client
	var err error
	if cfg.Ollama.Host != "" {
		ollamaURL, _ := url.Parse(cfg.Ollama.Host)
		httpClient := http.Client{
			Timeout: timeout * time.Second,
		}
		ollama = api.NewClient(ollamaURL, &httpClient)
	} else {
		ollama, err = api.ClientFromEnvironment()

	}

	if err != nil {
		return nil, fmt.Errorf("failed to initialize ollama client: %s", err)
	}

	return ollama, nil

}

// DownloadModelsOnStartup checks if the model configured in `config.yml` is downloaded locally. If not download the model
//
// This is meant to be called on startup
func DownloadModelsOnStartup(ctx context.Context, ollama *api.Client) error {
	list, err := ollama.List(ctx)
	if err != nil {
		return fmt.Errorf("failed to get ollama models: %s", err)
	}

	cfg := config.LoadConfig()
	for _, m := range list.Models {
		if m.Name == cfg.Ollama.Model {
			log.Infof("Ollama model %s found locally. Skip downloading from internet", cfg.Ollama.Model)
			return nil
		}
	}

	log.Infof("Downloading model %s from internet", cfg.Ollama.Model)
	err = DownloadModel(ctx, ollama, cfg.Ollama.Model)
	if err != nil {
		log.Fatalf("failed to download AI model from internet: %s", err)
	}

	return nil
}

// DownloadModel downloads a model using ollama
func DownloadModel(ctx context.Context, ollama *api.Client, model string) error {
	downloadReq := &api.PullRequest{
		Model: model,
	}

	// This progress function handles the streaming download logs in your terminal
	progressFunc := func(resp api.ProgressResponse) error {
		if resp.Status != "" {
			if resp.Total > 0 {
				percent := (float64(resp.Completed) / float64(resp.Total)) * 100
				log.Infof("Pulling %s: %s (%.2f%%)", model, resp.Status, percent)
			} else {
				log.Infof("Pulling %s: %s", model, resp.Status)
			}
		}
		return nil
	}

	err := ollama.Pull(ctx, downloadReq, progressFunc)
	if err != nil {
		return fmt.Errorf("failed pulling model: %w", err)
	}

	log.Infof("Successfully downloaded %s!", model)

	return nil
}

func init() {
	command.Register(cmd)
}
