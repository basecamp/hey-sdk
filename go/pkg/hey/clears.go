package hey

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// clearingBody renders a generated request body for an update, sending as "" each member
// whose clear flag is set.
//
// The generated payloads carry their strings as plain `string` with omitempty, so "" is
// how they spell "leave it alone" and can't spell "clear it". HEY reads the difference
// on the wire: a member left out is kept, and a member sent as "" is cleared. So the
// body is marshaled from the generated type, whose tags name every key, and only the
// cleared members are then written in as "". body is the generated request content, one
// wrapper key (`{"sticky": {...}}`) around the payload; clears maps a payload member's
// wire key to its flag.
func clearingBody(body any, clears map[string]bool) (io.Reader, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	var wrapped map[string]map[string]json.RawMessage
	if err := json.Unmarshal(raw, &wrapped); err != nil {
		return nil, err
	}
	if len(wrapped) != 1 {
		return nil, fmt.Errorf("hey: an update body has one wrapper key, got %d", len(wrapped))
	}
	for wrapper, payload := range wrapped {
		if payload == nil {
			payload = map[string]json.RawMessage{}
			wrapped[wrapper] = payload
		}
		for key, clear := range clears {
			if clear {
				payload[key] = json.RawMessage(`""`)
			}
		}
	}
	data, err := json.Marshal(wrapped)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(data), nil
}
