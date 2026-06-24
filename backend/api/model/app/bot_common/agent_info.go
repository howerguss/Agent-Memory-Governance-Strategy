package bot_common

type BotInfo struct {
	BotId        int64         `json:"bot_id,omitempty"`
	Name         string        `json:"name,omitempty"`
	Description  string        `json:"description,omitempty"`
	IconUri      string        `json:"icon_uri,omitempty"`
	MemoryPolicy *MemoryPolicy `json:"memory_policy,omitempty"`
}

type BotInfoForUpdate struct {
	Name         *string       `json:"name,omitempty"`
	Description  *string       `json:"description,omitempty"`
	IconUri      *string       `json:"icon_uri,omitempty"`
	MemoryPolicy *MemoryPolicy `json:"memory_policy,omitempty"`
}
