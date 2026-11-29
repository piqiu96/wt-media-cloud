package model

// PublicationCopy prefills a new form, including the original output selection.
type PublicationCopy struct {
	Platform          string      `json:"platform"`
	CategoryID        int64       `json:"category_id,string"`
	CompositeOutputID int64       `json:"composite_output_id,string"`
	Content           CopyContent `json:"content"`
}
type CopyContent struct {
	Title       string           `json:"title,omitempty"`
	Bilibili    *BilibiliContent `json:"bilibili,omitempty"`
	Description string           `json:"description"`
	Topics      string           `json:"topics"`
	Declaration string           `json:"declaration"`
}
