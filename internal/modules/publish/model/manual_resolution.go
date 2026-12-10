package model

import (
	"net/url"
	"strconv"
	"strings"
)

// NormalizeManual 只用于人工补录。Agent 观测继续校验原始回执与精确链接。
func (r ResultResolution) NormalizeManual(platform string, existingReceipt *string) (ResultResolution, bool) {
	if r.PlatformCoverURL != "" {
		return r, false
	}
	if r.TargetURL != "" && (r.Conclusion == StatusReviewing || r.Conclusion == StatusPublished) {
		id, canonical := manualPublicationLink(platform, r.TargetURL, true)
		if id == "" || r.PlatformSubmissionID != "" && r.PlatformSubmissionID != id {
			return r, false
		}
		r.PlatformSubmissionID, r.TargetURL = id, canonical
	}
	if r.Conclusion == StatusPublished {
		id, canonical := manualPublicationLink(platform, r.WorkURL, false)
		if id == "" || r.PlatformWorkID != "" && r.PlatformWorkID != id {
			return r, false
		}
		r.PlatformWorkID, r.WorkURL = id, canonical
		if r.PlatformSubmissionID == "" && existingReceipt != nil {
			r.PlatformSubmissionID = *existingReceipt
		}
		if r.PlatformSubmissionID == "" && platform == "bilibili" {
			r.PlatformSubmissionID = id
		}
	}
	if existingReceipt != nil && *existingReceipt != "" && (r.Conclusion == StatusPublished || r.Conclusion == StatusReviewing) && r.PlatformSubmissionID != *existingReceipt {
		return r, false
	}
	return r, r.ValidManualFor(platform)
}

func manualPublicationLink(platform, raw string, receipt bool) (id, canonical string) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.RawPath != "" {
		return "", ""
	}
	if platform == "bilibili" && u.Host == "www.bilibili.com" && strings.HasPrefix(u.Path, "/video/") {
		video := strings.TrimSuffix(strings.TrimPrefix(u.Path, "/video/"), "/")
		if strings.HasPrefix(video, "av") {
			id = video[2:]
		} else {
			id = bilibiliAVID(video)
		}
		if decimalIdentity(id) {
			return id, "https://www.bilibili.com/video/av" + id
		}
	}
	if platform != "baidu" {
		return "", ""
	}
	host, path, key, prefix := "mbd.baidu.com", "/newspage/data/videolanding", "nid", "sv_"
	if receipt {
		host, path, key, prefix = "baijiahao.baidu.com", "/builder/preview/s", "id", ""
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || u.Host != host || u.Path != path || len(query[key]) != 1 || !strings.HasPrefix(query.Get(key), prefix) {
		return "", ""
	}
	id = strings.TrimPrefix(query.Get(key), prefix)
	if !decimalIdentity(id) {
		return "", ""
	}
	return id, "https://" + host + path + "?" + key + "=" + prefix + id
}

func bilibiliAVID(bv string) string {
	const alphabet = "FcwAPNKTMug3GV5Lj7EJnHpWsx4tb8haYeviqBz6rkCy12mUSDQX9RdoZf"
	const aidBit = uint64(1 << 51)
	const aidXOR = uint64(23442827791579)
	if len(bv) != 12 || !strings.HasPrefix(bv, "BV1") {
		return ""
	}
	encoded := []byte(bv)
	encoded[3], encoded[9] = encoded[9], encoded[3]
	encoded[4], encoded[7] = encoded[7], encoded[4]
	var number uint64
	for _, digit := range encoded[3:] {
		value := strings.IndexByte(alphabet, digit)
		if value < 0 {
			return ""
		}
		number = number*uint64(len(alphabet)) + uint64(value)
	}
	if number < aidBit || number >= 2*aidBit {
		return ""
	}
	return strconv.FormatUint((number&(aidBit-1))^aidXOR, 10)
}
