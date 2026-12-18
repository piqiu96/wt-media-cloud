package storage

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

const testDigest = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

func TestSourceKeyUsesMaterialIdentity(t *testing.T) {
	key, err := SourceKey(42, testDigest, "mp4")
	if err != nil {
		t.Fatalf("SourceKey() error = %v", err)
	}
	if want := "media-ku/material/42_" + testDigest + ".mp4"; key != want {
		t.Fatalf("SourceKey() = %q, want %q", key, want)
	}
}

func TestSourceKeyIsStableAcrossPreparationsAndSeparatesMaterials(t *testing.T) {
	first, err := SourceKey(42, testDigest, "mp4")
	if err != nil {
		t.Fatal(err)
	}
	changed, err := SourceKey(42, strings.Repeat("a", 64), "mp4")
	if err != nil {
		t.Fatal(err)
	}
	other, err := SourceKey(43, testDigest, "mp4")
	if err != nil {
		t.Fatal(err)
	}
	if first == changed || first == other {
		t.Fatalf("keys %q %q %q", first, changed, other)
	}
}

// The extension reaches a key, so a value that carries a separator would move the
// object somewhere the caller did not ask for. Each arm is a shape a caller could
// plausibly pass: an empty extension, one with a slash, one with an inner dot, one
// with a trailing space, and one long enough to be a sentence rather than a media
// type. They are refused by two rules between them — the character check for the
// separators and the space, the length check for the last — and not by one rule
// per arm; see the note on `validateExtension` for the guard that was deleted
// after a mutation showed it overlapped the character check exactly.
func TestKeyBuildersRefuseAnExtensionThatCouldMoveTheObject(t *testing.T) {
	for _, extension := range []string{"", "mp/4", "m.p4", "mp4 ", "verylongextension"} {
		if _, err := SourceKey(42, testDigest, extension); err == nil {
			t.Errorf("SourceKey accepted extension %q", extension)
		}
	}
	// A leading dot is a spelling of the same extension, not a different one, so
	// it is normalised rather than refused.
	key, err := SourceKey(42, testDigest, ".MP4")
	if err != nil {
		t.Fatalf("SourceKey(.MP4) error = %v", err)
	}
	if want := "media-ku/material/42_" + testDigest + ".mp4"; key != want {
		t.Fatalf("SourceKey(.MP4) = %q, want %q", key, want)
	}
}

func TestKeyBuildersRefuseAMalformedDigestOrIdentity(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		digest   string
		material int64
	}{
		{"short digest", strings.Repeat("a", 63), 42},
		{"long digest", strings.Repeat("a", 65), 42},
		{"non-hex digest", strings.Repeat("z", 64), 42},
		{"empty digest", "", 42},
		{"zero material", testDigest, 0},
		{"negative material", testDigest, -1},
	} {
		if _, err := SourceKey(testCase.material, testCase.digest, "mp4"); err == nil {
			t.Errorf("%s: SourceKey accepted it", testCase.name)
		}
	}
	// The digest is case-insensitive because the same bytes can be rendered
	// either way; normalising here keeps two spellings from naming two objects.
	upper, err := SourceKey(42, strings.ToUpper(testDigest), "mp4")
	if err != nil {
		t.Fatalf("SourceKey(uppercase) error = %v", err)
	}
	lower, err := SourceKey(42, testDigest, "mp4")
	if err != nil {
		t.Fatal(err)
	}
	if upper != lower {
		t.Fatalf("case changed the key: %q vs %q", upper, lower)
	}
}

func TestValidateKeyRefusesWhatCouldLeaveThePrefix(t *testing.T) {
	for _, key := range []string{"", "/absolute", "..", "a/../b", "a//b", `a\b`} {
		if err := validateKey(key); err == nil {
			t.Errorf("validateKey accepted %q", key)
		}
	}
	for _, key := range []string{"materials/42/x.mp4", "materials/42/.staging/t.mp4"} {
		if err := validateKey(key); err != nil {
			t.Errorf("validateKey rejected %q: %v", key, err)
		}
	}
}

func TestNormalisePrefixAlwaysEndsAtASegmentBoundary(t *testing.T) {
	for input, want := range map[string]string{
		"":          "",
		"   ":       "",
		"/":         "",
		"dev":       "dev/",
		"dev/":      "dev/",
		"/dev/":     "dev/",
		" dev/v2/ ": "dev/v2/",
	} {
		if got := normalisePrefix(input); got != want {
			t.Errorf("normalisePrefix(%q) = %q, want %q", input, got, want)
		}
	}
}

// Every method of the unconfigured store has to fail, and with the same error:
// a store that answered one call by doing nothing would turn a missing secret
// into a silent no-op somewhere much further from the cause.
func TestTheUnconfiguredStoreRefusesEveryCall(t *testing.T) {
	var store Store = notConfiguredStore{}
	ctx := context.Background()
	calls := map[string]func() error{
		"PresignGet": func() error { _, err := store.PresignGet(ctx, "materials/42/x.mp4", time.Minute); return err },
		"Stat":       func() error { _, err := store.Stat(ctx, "materials/42/x.mp4"); return err },
		"Put":        func() error { return store.Put(ctx, "materials/42/x.mp4", strings.NewReader(""), 0, "video/mp4") },
		"Remove":     func() error { return store.Remove(ctx, "materials/42/x.mp4") },
	}
	if count := reflect.TypeOf((*Store)(nil)).Elem().NumMethod(); len(calls) != count {
		t.Fatalf("store methods=%d checks=%d", count, len(calls))
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, ErrNotConfigured) {
			t.Errorf("%s error = %v, want ErrNotConfigured", name, err)
		}
	}
}
