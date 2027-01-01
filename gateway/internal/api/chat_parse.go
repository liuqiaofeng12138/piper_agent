package api

import (
	"encoding/json"
	"net/http"
)

type chatRequest struct {
	ConversationID string `json:"conversation_id"`
	Message        string `json:"message"`
	Stream         bool   `json:"stream"`
}

func parseChatRequest(r *http.Request) (chatRequest, error) {
	req := chatRequest{Stream: true}
	err := json.NewDecoder(r.Body).Decode(&req)
	return req, err
}
