package bundle

import (
	"encoding/json"
	"testing"

	"github.com/HOANGQUANGMINH371195/Github-Zalo-Bot/internal/domain"
)

func TestRoundTrip(t *testing.T) {
	codec, err := New("a-long-test-encryption-key-32-bytes")
	if err != nil {
		t.Fatal(err)
	}
	want := domain.BotConfig{Version: 1, Repository: "owner/repo", GroupID: "123", ZaloCredentials: json.RawMessage(`{"imei":"x"}`)}
	encoded, err := codec.Encode(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := codec.Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if got.Repository != want.Repository || got.GroupID != want.GroupID || string(got.ZaloCredentials) != string(want.ZaloCredentials) {
		t.Fatalf("got %#v", got)
	}
}

func TestWrongPassword(t *testing.T) {
	a, _ := New("first-encryption-key-at-least-32")
	b, _ := New("other-encryption-key-at-least-32")
	encoded, _ := a.Encode(domain.BotConfig{Version: 1})
	if _, err := b.Decode(encoded); err == nil {
		t.Fatal("expected decode error")
	}
}
