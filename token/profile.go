package token

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/ipfs/go-cid"
	ipld "github.com/ipld/go-ipld-prime"
	"github.com/ipld/go-ipld-prime/codec/dagcbor"
	"github.com/ipld/go-ipld-prime/datamodel"

	"github.com/ucan-wg/go-ucan/pkg/command"
	"github.com/ucan-wg/go-ucan/token/internal/envelope"
)

// VerifyWithProfile verifies a canonical UCAN 1.0.0 delegation or invocation.
// Pin tag and the entire varsig header independently of the input. The callback
// must bind the issuer to the key, check profile-specific claims and verify the
// signature over the signed body (including the header and tag). Limit the input
// size before calling. The CID identifies the verified envelope only. Callers
// still need to validate proofs, authority and time bounds.
func VerifyWithProfile(raw []byte, tag string, header []byte,
	verify func(signature, signedBody []byte, payload datamodel.Node) error,
) (cid.Cid, error) {
	if verify == nil || len(header) == 0 || (tag != "ucan/dlg@1.0.0" && tag != "ucan/inv@1.0.0") {
		return cid.Undef, errors.New("invalid UCAN verification profile")
	}
	node, err := ipld.Decode(raw, dagcbor.Decode)
	if err != nil {
		return cid.Undef, fmt.Errorf("decode UCAN: %w", err)
	}
	if node.Kind() != datamodel.Kind_List || node.Length() != 2 {
		return cid.Undef, errors.New("expected a two-element UCAN envelope")
	}
	canonical, err := ipld.Encode(node, dagcbor.Encode)
	if err != nil || !bytes.Equal(raw, canonical) {
		return cid.Undef, errors.New("non-canonical UCAN envelope")
	}
	info, err := Inspect(node)
	if err != nil {
		return cid.Undef, err
	}
	if len(info.Signature) == 0 || info.Tag != tag || !bytes.Equal(info.VarsigBytes, header) {
		return cid.Undef, errors.New("unexpected UCAN signature, tag or header")
	}
	body, err := node.LookupByIndex(1)
	if err != nil {
		return cid.Undef, err
	}
	payload, err := body.LookupByString(tag)
	if err != nil {
		return cid.Undef, err
	}
	issuer, err := payload.LookupByString("iss")
	if err != nil {
		return cid.Undef, err
	}
	if s, err := issuer.AsString(); err != nil || s == "" {
		return cid.Undef, errors.New("expected a UCAN issuer")
	}
	cmd, err := payload.LookupByString("cmd")
	if err != nil {
		return cid.Undef, err
	}
	name, err := cmd.AsString()
	if err != nil {
		return cid.Undef, err
	}
	if _, err := command.Parse(name); err != nil {
		return cid.Undef, err
	}
	signed, err := ipld.Encode(body, dagcbor.Encode)
	if err != nil {
		return cid.Undef, err
	}
	if err := verify(info.Signature, signed, payload); err != nil {
		return cid.Undef, fmt.Errorf("verify UCAN profile: %w", err)
	}
	return envelope.CIDFromBytes(canonical)
}
