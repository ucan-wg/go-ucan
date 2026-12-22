package token_test

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/ipld/go-ipld-prime/datamodel"
	"github.com/multiformats/go-multibase"
	"github.com/ucan-wg/go-ucan/token"
)

// ucan-wg/spec 8072f3f23f451eaa1271269fe763aebcf294f4db,
// fixtures/1.0.0/{delegation,invocation}.json, first valid example of each.
const (
	dlg        = "ucan/dlg@1.0.0"
	inv        = "ucan/inv@1.0.0"
	delegation = "glhAjm4YpBUWgEVmBWSotkY7bjWxj9AJLs9NfQykfoF2LhKZ76lQH0B720Qq0/YxNu+dKuQLEzlfJvmYRnZGgI7dA6JhaEg0Ae0B7QETcW51Y2FuL2RsZ0AxLjAuMKdjYXVkeDhkaWQ6a2V5Ono2TWttSmNlVm9RU0hzNDVjUmVFWG9MdFdtMXdvc0NHOFJMeGZLd2h4b3F6b1RrQ2NjbWRoL2FjY291bnRjZXhwGmiCDLFjaXNzeDhkaWQ6a2V5Ono2TWttVDlqNmZWWnF6WFY4dTJ3VlZTdTQ5Z1lTUllHU1FuZHVXWEY2Zm9BSnJxemNwb2yAY3N1Yng4ZGlkOmtleTp6Nk1rbVQ5ajZmVlpxelhWOHUyd1ZWU3U0OWdZU1JZR1NRbmR1V1hGNmZvQUpycXplbm9uY2VMJ20r9pHkJ/yoNirD"
	invocation = "glhAQBGy4HrVn9/k+4tsJleY1xinlSodVMlDFXr7xOzq2djenLPKuc04CedEyOXMb2IwmC68K/hPuCRdJ4QLAkjlB6JhaEg0Ae0B7QETcW51Y2FuL2ludkAxLjAuMKhjY21kaS9tc2cvc2VuZGNleHD2Y2lhdBpo9XuAY2lzc3g4ZGlkOmtleTp6Nk1rZ0d5a045QVJORmpFem93VnE0bUxQMmtMNE5zeUFhREdYZUpGUTVxRTFiZmdjcHJmgGNzdWJ4OGRpZDprZXk6ejZNa2dHeWtOOUFSTkZqRXpvd1ZxNG1MUDJrTDROc3lBYURHWGVKRlE1cUUxYmZnZGFyZ3OgZW5vbmNlUAECAwQBAgMEAQIDBAECAwQ="
)

var header = []byte{0x34, 1, 0xed, 1, 0xed, 1, 0x13, 0x71}
var errSignature = errors.New("invalid Ed25519 signature")

func verify(sig, body []byte, p datamodel.Node) error {
	n, err := p.LookupByString("iss")
	if err != nil {
		return err
	}
	issuer, err := n.AsString()
	if err != nil {
		return err
	}
	key, ok := strings.CutPrefix(issuer, "did:key:")
	if !ok {
		return errors.New("expected did:key")
	}
	_, data, err := multibase.Decode(key)
	if err != nil {
		return err
	}
	pub, ok := bytes.CutPrefix(data, []byte{0xed, 1})
	if !ok || len(pub) != ed25519.PublicKeySize {
		return errors.New("expected Ed25519 key")
	}
	if !ed25519.Verify(pub, body, sig) {
		return errSignature
	}
	return nil
}

func TestVerifyWithProfile(t *testing.T) {
	for tag, encoded := range map[string]string{dlg: delegation, inv: invocation} {
		t.Run(tag, func(t *testing.T) {
			raw, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				t.Fatal(err)
			}
			id, err := token.VerifyWithProfile(raw, tag, header, verify)
			if err != nil || !id.Defined() {
				t.Fatalf("expected verified CID, got %v, %v", id, err)
			}
			raw[3] ^= 1 // first signature byte
			id, err = token.VerifyWithProfile(raw, tag, header, verify)
			if !errors.Is(err, errSignature) || id.Defined() {
				t.Fatalf("expected signature failure, got %v, %v", id, err)
			}
		})
	}
}

func TestRejectBeforeDispatch(t *testing.T) {
	raw, err := base64.StdEncoding.DecodeString(delegation)
	if err != nil {
		t.Fatal(err)
	}
	if id, err := token.VerifyWithProfile(raw, dlg, header, nil); err == nil || id.Defined() {
		t.Fatal("accepted nil verifier")
	}
	for _, tc := range []struct {
		name string
		data []byte
		tag  string
		hdr  []byte
	}{
		{"tag", raw, inv, header}, {"header", raw, dlg, []byte{1}}, {"version", raw, "ucan/dlg@0.9.0", header},
		{"noncanonical", append([]byte{0x98, 2}, raw[1:]...), dlg, header}, {"trailing", append(bytes.Clone(raw), 0), dlg, header},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, err := token.VerifyWithProfile(tc.data, tc.tag, tc.hdr, func(_, _ []byte, _ datamodel.Node) error { t.Fatal("unexpected verifier call"); return nil })
			if err == nil || id.Defined() {
				t.Fatal("accepted invalid envelope")
			}
		})
	}
}
