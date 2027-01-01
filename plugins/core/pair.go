package core

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
	"unsafe"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/util/keys"
	"golang.org/x/crypto/pbkdf2"
)

const pairCode = "BOTAURIC"

type phoneLinkingCache struct {
	jid         types.JID
	keyPair     *keys.KeyPair
	linkingCode string
	pairingRef  string
}

func PairPhoneCustom(ctx context.Context, client *whatsmeow.Client, phone string) (string, error) {
	phone = strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, phone)
	keyPair := keys.NewKeyPair()
	salt := make([]byte, 32)
	iv := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}
	linkKey := pbkdf2.Key([]byte(pairCode), salt, 2<<16, 32, sha256.New)
	block, err := aes.NewCipher(linkKey)
	if err != nil {
		return "", err
	}
	encrypted := make([]byte, 32)
	copy(encrypted, keyPair.Pub[:])
	cipher.NewCTR(block, iv).XORKeyStream(encrypted, encrypted)
	ephemeral := make([]byte, 80)
	copy(ephemeral[0:32], salt)
	copy(ephemeral[32:48], iv)
	copy(ephemeral[48:80], encrypted)
	jid := types.NewJID(phone, types.DefaultUserServer)
	id := client.DangerousInternals().GenerateRequestID()
	respChan := client.DangerousInternals().WaitResponse(id)
	node := waBinary.Node{
		Tag: "iq",
		Attrs: waBinary.Attrs{
			"id":    id,
			"type":  "set",
			"to":    types.ServerJID,
			"xmlns": "md",
		},
		Content: []waBinary.Node{{
			Tag: "link_code_companion_reg",
			Attrs: waBinary.Attrs{
				"jid":                           jid,
				"stage":                         "companion_hello",
				"should_show_push_notification": "true",
			},
			Content: []waBinary.Node{
				{Tag: "link_code_pairing_wrapped_companion_ephemeral_pub", Content: ephemeral},
				{Tag: "companion_server_auth_key_pub", Content: client.Store.NoiseKey.Pub[:]},
				{Tag: "companion_platform_id", Content: string(whatsmeow.PairClientSafari)},
				{Tag: "companion_platform_display", Content: "Safari (Mac OS)"},
				{Tag: "link_code_pairing_nonce", Content: []byte{0}},
			},
		}},
	}
	if err := client.DangerousInternals().SendNode(ctx, node); err != nil {
		client.DangerousInternals().CancelResponse(id, respChan)
		return "", err
	}
	var resp *waBinary.Node
	select {
	case resp = <-respChan:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if resp == nil {
		return "", fmt.Errorf("empty pairing response")
	}
	if errNode, ok := resp.GetOptionalChildByTag("error"); ok {
		return "", fmt.Errorf("pairing rejected: %v", errNode.Attrs)
	}
	refNode, ok := resp.GetOptionalChildByTag("link_code_companion_reg", "link_code_pairing_ref")
	if !ok {
		return "", fmt.Errorf("pairing ref missing")
	}
	ref, ok := refNode.Content.([]byte)
	if !ok {
		return "", fmt.Errorf("unexpected pairing ref type")
	}
	cache := &phoneLinkingCache{jid: jid, keyPair: keyPair, linkingCode: pairCode, pairingRef: string(ref)}
	field := reflect.ValueOf(client).Elem().FieldByName("phoneLinkingCache")
	atomicPtr := (*atomic.Pointer[phoneLinkingCache])(unsafe.Pointer(field.UnsafeAddr()))
	atomicPtr.Store(cache)
	return pairCode[:4] + "-" + pairCode[4:], nil
}
