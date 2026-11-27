package dto

type ServiceFeedback struct {
	GameExt string `json:"gameExt"`
	Type    string `json:"feedbackType"`
	Text    string `json:"feedbackText"`
}
