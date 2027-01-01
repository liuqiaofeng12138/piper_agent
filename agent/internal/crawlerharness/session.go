package crawlerharness

type Session struct {
	SessionID          string
	ValidatedTemplates map[string]string // validated template ID -> inferred engine, if known
	LastTemplateID     string
	LastRunID          string
	LastTokenID        string
	SelectedProxyID    string
	RunCount           int
}

func NewSession(convID string) *Session {
	return &Session{
		SessionID:          convID,
		ValidatedTemplates: make(map[string]string),
	}
}
