package developer_api

import "github.com/coze-dev/coze-studio/backend/api/model/app/bot_common"

type DraftBotUpdateRequest struct {
	BotID        int64                    `json:"bot_id,omitempty"`
	Name         *string                  `json:"name,omitempty"`
	Description  *string                  `json:"description,omitempty"`
	IconURI      *string                  `json:"icon_uri,omitempty"`
	MemoryPolicy *bot_common.MemoryPolicy `json:"memory_policy,omitempty"`
}

type DraftBotUpdateResponse struct {
	Data *DraftBotUpdateData `json:"data,omitempty"`
}

type DraftBotUpdateData struct {
	HasChange bool `json:"has_change,omitempty"`
}
