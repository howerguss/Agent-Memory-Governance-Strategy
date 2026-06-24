package developer_api

import "github.com/coze-dev/coze-studio/backend/api/model/app/bot_common"

type DraftBotCreateRequest struct {
	SpaceID      int64                    `json:"space_id,omitempty"`
	Name         string                   `json:"name,omitempty"`
	Description  string                   `json:"description,omitempty"`
	IconURI      string                   `json:"icon_uri,omitempty"`
	MemoryPolicy *bot_common.MemoryPolicy `json:"memory_policy,omitempty"`
}

type DraftBotCreateResponse struct {
	Data *DraftBotCreateData `json:"data,omitempty"`
}

type DraftBotCreateData struct {
	BotID int64 `json:"bot_id,omitempty"`
}
