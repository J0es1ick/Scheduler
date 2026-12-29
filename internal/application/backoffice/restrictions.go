package backoffice

type UserRestrictionsPatch struct {
	BotBlocked     *bool `json:"bot_blocked"`
	SupportBlocked *bool `json:"support_blocked"`
}
