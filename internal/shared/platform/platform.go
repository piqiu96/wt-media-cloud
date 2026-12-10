// Package platform defines canonical platform identifiers shared across modules.
package platform

const (
	Baidu       = "baidu"
	Bilibili    = "bilibili"
	Douyin      = "douyin"
	Xiaohongshu = "xiaohongshu"
)

// Publishable returns a fresh slice of platforms enabled across publishing,
// metrics, interaction, and replication flows.
func Publishable() []string {
	return []string{Baidu, Bilibili}
}

// IsPublishable reports whether p is enabled for publishing and operations flows.
func IsPublishable(p string) bool {
	return p == Baidu || p == Bilibili
}
