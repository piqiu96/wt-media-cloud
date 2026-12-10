package interaction

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
)

// platformInteractionActions declares supported interaction actions per platform.
// Actions not listed (such as "favorite") are rejected until verified on target platforms.
var platformInteractionActions = map[string]map[string]bool{
	platform.Baidu: {
		"first_comment":      true,
		"supplement_comment": true,
		"reply":              true,
		"pin":                true,
		"unpin":              true,
		"delete":             true,
	},
	platform.Bilibili: {
		"first_comment":      true,
		"supplement_comment": true,
		"reply":              true,
		"pin":                true,
		"unpin":              true,
		"delete":             true,
		"like":               true,
	},
}

var (
	ErrInteractionInvalid    = errors.New("invalid interaction request")
	ErrInteractionNotFound   = errors.New("interaction resource not found")
	ErrInteractionConflict   = errors.New("interaction state conflict")
	ErrInteractionLeaseStale = errors.New("interaction lease is stale")
	ErrInteractionBusy       = errors.New("interaction profile unavailable")
)

type Action struct {
	Step   int           `json:"step"`
	Action string        `json:"action"`
	Params *ActionParams `json:"params,omitempty"`
}

type ActionParams struct {
	Content         string `json:"content,omitempty"`
	TargetCommentID string `json:"target_comment_id,omitempty"`
	TargetFromStep  int    `json:"target_from_step,omitempty"`
}

func producesComment(action string) bool {
	return action == "first_comment" || action == "supplement_comment" || action == "reply"
}

func prepareActions(p string, actions []Action) error {
	supported, ok := platformInteractionActions[p]
	if !ok || len(actions) == 0 || len(actions) > 8 {
		return ErrInteractionInvalid
	}
	marks := map[string]bool{}
	for index, action := range actions {
		if action.Step != index+1 || !supported[action.Action] {
			return ErrInteractionInvalid
		}
		if action.Action == "like" || action.Action == "favorite" {
			if action.Params != nil || marks[action.Action] {
				return ErrInteractionInvalid
			}
			marks[action.Action] = true
			continue
		}
		params := action.Params
		if params == nil {
			return ErrInteractionInvalid
		}
		params.Content = strings.TrimSpace(params.Content)
		if !utf8.ValidString(params.Content) || utf8.RuneCountInString(params.Content) > 1000 ||
			producesComment(action.Action) != (params.Content != "") {
			return ErrInteractionInvalid
		}
		switch action.Action {
		case "first_comment", "supplement_comment":
			if params.TargetCommentID != "" || params.TargetFromStep != 0 {
				return ErrInteractionInvalid
			}
		case "reply", "pin", "unpin", "delete":
			if params.TargetFromStep == 0 {
				if !validPlatformID(params.TargetCommentID) {
					return ErrInteractionInvalid
				}
			} else if params.TargetCommentID != "" || params.TargetFromStep < 1 || params.TargetFromStep >= action.Step ||
				!producesComment(actions[params.TargetFromStep-1].Action) {
				return ErrInteractionInvalid
			}
		default:
			return ErrInteractionInvalid
		}
	}
	return nil
}

func validPlatformID(id string) bool {
	if id == "" || len(id) > 255 {
		return false
	}
	for _, character := range []byte(id) {
		if character <= ' ' || character >= 127 {
			return false
		}
	}
	return true
}
