package model

import "github.com/wt-media/wt-media-cloud/internal/infra/media"

const (
	FilesPrefix       = "file-ku/files/"
	UploadPrefix      = FilesPrefix + "upload/"
	OutputPrefix      = FilesPrefix + "generated/output/"
	PublicationPrefix = FilesPrefix + "generated/publication/"
	GeneratedPrefix   = FilesPrefix + "generated/"
	ThumbnailPrefix   = FilesPrefix + "thumbnail/"
)

type Directory struct {
	Aspect     media.Aspect `json:"-"`
	FilterTeam int64        `json:"-"`
	ID         string       `json:"id"`
	Label      string       `json:"label"`
	Type       string       `json:"type,omitempty"`
	Parent     string       `json:"parent,omitempty"`
	Prefix     string       `json:"-"`
}

func Directories() []Directory {
	return []Directory{
		{ID: "all", Label: "全部"},
		{ID: "upload", Label: "上传文件", Prefix: UploadPrefix},
		{ID: "upload/image", Label: "图片", Type: "image", Parent: "upload", Prefix: UploadPrefix + "image/"},
		{ID: "upload/video", Label: "视频", Type: "video", Parent: "upload", Prefix: UploadPrefix + "video/"},
		{ID: "generated", Label: "系统文件", Type: "image", Prefix: GeneratedPrefix},
		{ID: "generated/output", Label: "成片封面", Type: "image", Parent: "generated", Prefix: OutputPrefix},
		{ID: "generated/publication", Label: "发布封面", Type: "image", Parent: "generated", Prefix: PublicationPrefix},
	}
}
