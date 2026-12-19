package model

// PublicationCopy prefills a new form according to source task status.
type PublicationCopy struct {
	Platform          string      `json:"platform"`
	CategoryID        int64       `json:"category_id,string"`
	CompositeOutputID int64       `json:"composite_output_id,string,omitempty"`
	Content           CopyContent `json:"content"`
}
type CopyContent struct {
	CoverCrop         *CoverCrop `json:"cover_crop,omitempty"`
	PortraitCoverCrop *CoverCrop `json:"portrait_cover_crop,omitempty"`
	SpaceCoverCrop    *CoverCrop `json:"space_cover_crop,omitempty"`

	Title               string           `json:"title,omitempty"`
	Bilibili            *BilibiliContent `json:"bilibili,omitempty"`
	Description         string           `json:"description"`
	Topics              string           `json:"topics"`
	Declaration         string           `json:"declaration"`
	CoverFileID         int64            `json:"cover_file_id,string,omitempty"`
	PortraitCoverFileID int64            `json:"portrait_cover_file_id,string,omitempty"`
	SpaceCoverFileID    int64            `json:"space_cover_file_id,string,omitempty"`
	CoverRender         *CoverRender     `json:"cover_render,omitempty"`
	PortraitCoverRender *CoverRender     `json:"portrait_cover_render,omitempty"`
	SpaceCoverRender    *CoverRender     `json:"space_cover_render,omitempty"`
}
