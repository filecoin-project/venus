package types

import (
	"bytes"
	"testing"

	"github.com/filecoin-project/go-address"
	"github.com/filecoin-project/go-state-types/abi"
	"github.com/ipfs/go-cid"
	"github.com/stretchr/testify/require"
	cbg "github.com/whyrusleeping/cbor-gen"
)

func testActorFields(t *testing.T) (cid.Cid, cid.Cid, *address.Address) {
	t.Helper()
	code, err := abi.CidBuilder.Sum([]byte("code"))
	require.NoError(t, err)
	head, err := abi.CidBuilder.Sum([]byte("head"))
	require.NoError(t, err)
	delegated, err := address.NewDelegatedAddress(10, []byte{1})
	require.NoError(t, err)
	return code, head, &delegated
}

func marshalActor(t *testing.T, record cbg.CBORMarshaler) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, record.MarshalCBOR(&buf))
	return buf.Bytes()
}

func TestActorRecordFieldCounts(t *testing.T) {
	code, head, delegated := testActorFields(t)

	v4 := &ActorV4{Code: code, Head: head, Nonce: 3, Balance: NewInt(7)}
	v5 := &ActorV5{Code: code, Head: head, Nonce: 3, Balance: NewInt(7), DelegatedAddress: delegated}
	v6 := &ActorV6{Type: "storageminer", Head: head, Nonce: 3, Balance: NewInt(7), DelegatedAddress: delegated}

	for _, tc := range []struct {
		name   string
		record cbg.CBORMarshaler
		fields uint64
	}{
		{"v4", v4, 4},
		{"v5", v5, 5},
		{"v6", v6, 5},
	} {
		raw := marshalActor(t, tc.record)
		reader := cbg.NewCborReader(bytes.NewReader(raw))
		major, fields, err := reader.ReadHeader()
		require.NoErrorf(t, err, tc.name)
		require.Equalf(t, byte(cbg.MajArray), major, tc.name)
		require.Equalf(t, tc.fields, fields, "%s record must keep %d fields", tc.name, tc.fields)
	}
}

func TestDecodeActorRecordDiscriminatesByVersion(t *testing.T) {
	code, head, delegated := testActorFields(t)

	v4 := &ActorV4{Code: code, Head: head, Nonce: 3, Balance: NewInt(7)}
	v5 := &ActorV5{Code: code, Head: head, Nonce: 3, Balance: NewInt(7), DelegatedAddress: delegated}
	v6 := &ActorV6{Type: "storageminer", Head: head, Nonce: 3, Balance: NewInt(7), DelegatedAddress: delegated}

	decoded, err := DecodeActorRecord(marshalActor(t, v4))
	require.NoError(t, err)
	require.Equal(t, v4, decoded)

	decoded, err = DecodeActorRecord(marshalActor(t, v5))
	require.NoError(t, err)
	require.Equal(t, v5, decoded)

	decoded, err = DecodeActorRecord(marshalActor(t, v6))
	require.NoError(t, err)
	require.Equal(t, v6, decoded)

	_, err = DecodeActorRecord([]byte{0x83, 0x00, 0x00, 0x00})
	require.Error(t, err)
}

func TestActorVersionConversions(t *testing.T) {
	code, head, delegated := testActorFields(t)
	actor := &Actor{Code: code, Head: head, Nonce: 3, Balance: NewInt(7), DelegatedAddress: delegated, Type: "storageminer"}

	require.Equal(t, &ActorV4{Code: code, Head: head, Nonce: 3, Balance: NewInt(7)}, actor.Tov4())
	require.Equal(t, &ActorV5{Code: code, Head: head, Nonce: 3, Balance: NewInt(7), DelegatedAddress: delegated}, actor.Tov5())
	require.Equal(t, &ActorV6{Type: "storageminer", Head: head, Nonce: 3, Balance: NewInt(7), DelegatedAddress: delegated}, actor.Tov6("storageminer"))

	require.Equal(t, actor, AsActorFromV5(actor.Tov5(), "storageminer"))
	require.Equal(t, &Actor{
		Code:             cid.Undef,
		Head:             head,
		Nonce:            3,
		Balance:          NewInt(7),
		DelegatedAddress: delegated,
		Type:             "storageminer",
	}, AsActorFromV6(actor.Tov6("storageminer"), cid.Undef))
}
