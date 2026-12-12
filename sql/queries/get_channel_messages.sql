-- name: GetChannelMessages :many
-- GetChannelMessages gets the last n messages sent in a channel, in a specific guild
SELECT *
FROM messages
WHERE guild_id = $1 AND channel_id = $2
ORDER BY created_at DESC
LIMIT $3;
