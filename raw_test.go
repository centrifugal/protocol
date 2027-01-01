package protocol

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// Raw is how payloads are held: an already encoded JSON value for JSON, any
// bytes for Protobuf. Its JSON methods are what encoding/json uses for it.

func TestRaw_MarshalJSON(t *testing.T) {
	// Like json.RawMessage.
	std, err := json.Marshal(struct{ Data *json.RawMessage }{Data: &json.RawMessage{'{', '}'}})
	require.NoError(t, err)
	raw, err := json.Marshal(struct{ Data *Raw }{Data: &Raw{'{', '}'}})
	require.NoError(t, err)
	require.Equal(t, string(std), string(raw))

	// Nothing is null, as cfjson.AppendRaw writes it.
	for _, raw := range []Raw{nil, {}, Raw("\n\n"), Raw("\r\n\r")} {
		data, nullErr := raw.MarshalJSON()
		require.NoError(t, nullErr)
		require.Equal(t, "null", string(data))
	}

	// Newlines are dropped: they delimit messages in a frame.
	data, err := Raw("{\n  \"key\": \"value\"\n}").MarshalJSON()
	require.NoError(t, err)
	require.Equal(t, `{  "key": "value"}`, string(data))

	// Carriage returns are dropped too, and r itself is left as it was.
	crlf := Raw("{\r\n  \"key\":\r\r\"a\\r\\nb\"\r\n}")
	before := string(crlf)
	data, err = crlf.MarshalJSON()
	require.NoError(t, err)
	require.Equal(t, `{  "key":"a\r\nb"}`, string(data))
	require.Equal(t, before, string(crlf))
}

func TestRaw_UnmarshalJSON(t *testing.T) {
	var nilRaw *Raw
	require.Error(t, nilRaw.UnmarshalJSON([]byte(`{}`)))

	// A Raw holds a copy of what it was decoded from.
	var r Raw
	data := []byte(`{"key": "value"}`)
	require.NoError(t, r.UnmarshalJSON(data))
	data[0] = 'X'
	require.Equal(t, `{"key": "value"}`, string(r))
}

// In Server-Sent Events a line ends at LF, CRLF and a single CR, so none of
// them may be in an encoded message, whatever whitespace payloads have.
func TestRaw_NoLineBreaksInEncodedMessages(t *testing.T) {
	payload := Raw("{\r\n\"a\":1,\r\r\"b\":2\r}")
	pub := &Publication{Data: payload, Info: &ClientInfo{User: "u", ConnInfo: payload, ChanInfo: payload}}
	for name, reply := range map[string]*Reply{
		"push":    {Push: &Push{Channel: "ch", Pub: pub}},
		"recover": {Id: 1, Subscribe: &SubscribeResult{Publications: []*Publication{pub}}},
		"rpc":     {Id: 1, Rpc: &RPCResult{Data: payload}},
	} {
		data, err := NewJSONReplyEncoder().Encode(reply)
		require.NoError(t, err, name)
		require.NotContains(t, string(data), "\r", name)
		require.NotContains(t, string(data), "\n", name)
		require.Contains(t, string(data), `{"a":1,"b":2}`, name)
		require.True(t, json.Valid(data), name)
	}
}
