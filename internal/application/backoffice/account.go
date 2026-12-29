package backoffice

type AccessRequest struct {
	Token   string          `json:"token"`
	Action  string          `json:"action"`
	Code    string          `json:"code"`
	Choices map[string]bool `json:"choices"`
}

type AccessResult struct {
	Message string               `json:"message"`
	Code    string               `json:"code,omitempty"`
	Actions []string             `json:"actions,omitempty"`
	Options map[string][2]string `json:"options,omitempty"`
}
