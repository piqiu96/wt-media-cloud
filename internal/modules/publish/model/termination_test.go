package model

import (
	"strings"
	"testing"
)

func TestCancellationRequiresRevisionAndOptionalReason(t *testing.T) {
	for _, v := range []Cancellation{{}, {ExpectedRevision: 1, Reason: strings.Repeat("因", 201)}} {
		if v.Valid() {
			t.Fatalf("invalid cancellation accepted: %+v", v)
		}
	}
	for _, v := range []Cancellation{
		{ExpectedRevision: 1},
		{ExpectedRevision: 1, Reason: ""},
		{ExpectedRevision: 1, Reason: strings.Repeat("因", 200)},
	} {
		if !v.Valid() {
			t.Fatalf("valid cancellation rejected: %+v", v)
		}
	}
}

func TestBilibiliBVIDRoundTripAndSuggestions(t *testing.T) {
	cases := []struct {
		aid string
		bv  string
	}{
		{"117590282275872", "BV135WM6uE4A"},
		{"2", "BV1xx411c7mD"},
	}
	for _, tc := range cases {
		gotBV := BilibiliBVID(tc.aid)
		if gotBV != tc.bv {
			t.Fatalf("BilibiliBVID(%s) = %s, want %s", tc.aid, gotBV, tc.bv)
		}
		if gotAID := bilibiliAVID(gotBV); gotAID != tc.aid {
			t.Fatalf("bilibiliAVID(%s) = %s, want %s", gotBV, gotAID, tc.aid)
		}
		aid := tc.aid
		if got := SuggestedWorkURL("bilibili", &aid); got != "https://www.bilibili.com/video/"+tc.bv {
			t.Fatalf("SuggestedWorkURL = %s", got)
		}
	}
	articleID := "1882371730190912814"
	if got := PreviewURL("baidu", &articleID); got != "https://baijiahao.baidu.com/builder/preview/s?id=1882371730190912814" {
		t.Fatalf("PreviewURL = %s", got)
	}
}
