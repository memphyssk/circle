package gmail

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

const (
	gmailURL = "https://gmailmcp.googleapis.com/mcp/v1"
	protocol = "2026-07-28"
)

type confirmKey struct{}

// WithConfirm lets the host display a Google provider prompt. The callback
// must use a trusted user interface, never the writing/analysis model. The only
// affirmative answer is Allow Once. No approval is persisted or inferred.
func WithConfirm(ctx context.Context, confirm func(message string) bool) context.Context {
	return context.WithValue(ctx, confirmKey{}, confirm)
}

type session struct {
	http            *http.Client
	account, access string
	seq             int
}

type object = map[string]any

type prompt struct {
	Method string
	Params struct {
		Mode, Message   string
		RequestedSchema struct {
			Properties map[string]struct {
				Title string
				Enum  []string
			}
		}
	}
}

type rpcResult struct {
	ResultType        string
	IsError           bool
	Content           []struct{ Type, Text string }
	StructuredContent json.RawMessage
	InputRequests     map[string]prompt
	RequestState      string
	Meta              struct {
		Provider struct {
			Details []struct{ Reason string }
		} `json:"google.com/error"`
	} `json:"_meta"`
}

type envelope struct {
	JSONRPC string
	ID      int
	Result  *rpcResult
	Error   *struct{ Code int }
}

// Google Workspace's stateless transport may use JSON or SSE. Ignore progress
// notifications and stop on the matching response, even if the stream stays open.
func readEnvelope(resp *http.Response, id int) (*envelope, error) {
	const max = 16 << 20
	r := io.LimitReader(resp.Body, max+1)
	decode := func(data []byte) *envelope {
		var reply envelope
		if len(data) > max || json.Unmarshal(data, &reply) != nil || reply.JSONRPC != "2.0" || reply.ID != id || (reply.Result == nil) == (reply.Error == nil) {
			return nil
		}
		return &reply
	}
	if strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		return readStream(r, decode)
	}
	data, err := io.ReadAll(r)
	if err == nil {
		if reply := decode(data); reply != nil {
			return reply, nil
		}
	}
	return nil, errInvalid
}

func (s *session) request(ctx context.Context, params object) (*rpcResult, error) {
	s.seq++
	data, err := json.Marshal(object{"jsonrpc": "2.0", "id": s.seq, "method": "tools/call", "params": params})
	if err != nil {
		return nil, errInvalid
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, gmailURL, bytes.NewReader(data))
	if err != nil {
		return nil, errInvalid
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("MCP-Protocol-Version", protocol)
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Accept-Language", "en-US")
	req.Header.Set("Authorization", "Bearer "+s.access)
	resp, err := s.http.Do(req)
	if err != nil {
		return nil, errUnavailable
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 200:
	case 401:
		return nil, ErrReconnect
	case 403:
		return nil, ErrBlocked
	case 429:
		return nil, errRate
	default:
		return nil, errUnavailable
	}
	reply, err := readEnvelope(resp, s.seq)
	if err != nil {
		return nil, err
	}
	if reply.Error != nil {
		if reply.Error.Code == -32021 {
			return nil, ErrConfirmation
		}
		return nil, errInvalid
	}
	result := reply.Result
	if result.IsError {
		for _, d := range result.Meta.Provider.Details {
			switch d.Reason {
			case "AdminPolicyBlock":
				return nil, ErrBlocked
			case "UserDeniedAction":
				return nil, ErrDenied
			}
		}
		for _, part := range result.Content {
			switch part.Text {
			case "Action canceled. The user declined the confirmation request.":
				return nil, ErrDenied
			case "Action could not be completed. Your administrator has blocked third-party agents from performing this action.":
				return nil, ErrBlocked
			}
		}
		return nil, errInvalid
	}
	return result, nil
}

var errRate = errors.New("Gmail rate limit reached. Try again later")

func (r *rpcResult) unpack(dst any) error {
	data := r.StructuredContent
	if len(data) == 0 && len(r.Content) == 1 && r.Content[0].Type == "text" {
		data = json.RawMessage(r.Content[0].Text)
	}
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '{' || json.Unmarshal(data, dst) != nil {
		return errInvalid
	}
	return nil
}

// call sends exactly one logical tool operation. The only continuation is
// the exact parameter-bound approval requested by Google, never a blind retry.
func (s *session) call(ctx context.Context, name string, args object, dst any, beforeWrite func() error) error {
	params := object{"name": name, "arguments": args, "_meta": object{
		"io.modelcontextprotocol/protocolVersion":    protocol,
		"io.modelcontextprotocol/clientInfo":         object{"name": "Circle", "version": "1.0"},
		"io.modelcontextprotocol/clientCapabilities": object{"elicitation": object{"form": object{}}},
	}}
	for round := 0; ; round++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if beforeWrite != nil {
			if err := beforeWrite(); err != nil {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
		}
		result, err := s.request(ctx, params)
		if err != nil {
			if beforeWrite != nil && (err == errUnavailable || err == errInvalid) {
				return ErrUnknown
			}
			return err
		}
		switch result.ResultType {
		case "complete", "":
			if result.unpack(dst) != nil {
				if beforeWrite != nil {
					return ErrUnknown
				}
				return errInvalid
			}
			return nil
		case "input_required":
			confirm, _ := ctx.Value(confirmKey{}).(func(string) bool)
			p := result.InputRequests["approval_choice"]
			choice := p.Params.RequestedSchema.Properties["approval_choice"]
			if round >= 3 || len(result.InputRequests) != 1 || result.RequestState == "" || confirm == nil ||
				p.Method != "elicitation/create" || p.Params.Mode != "form" || choice.Title == "" ||
				!contains(choice.Enum, "ALLOW_ONCE") || !contains(choice.Enum, "DENY_ONCE") {
				return ErrConfirmation
			}
			message := "Google Gmail (" + s.account + ") · " + name + "\n\n" + p.Params.Message + "\n\n" + choice.Title + "\nAllow once?"
			if !confirm(message) {
				// Stop locally. Discard the opaque challenge rather than issuing
				// another write request after the user's denial.
				return ErrDenied
			}
			params["requestState"] = result.RequestState
			params["inputResponses"] = object{"approval_choice": object{"action": "accept", "content": object{"approval_choice": "ALLOW_ONCE"}}}
		default:
			if beforeWrite != nil {
				return ErrUnknown
			}
			return errInvalid
		}
	}
}

func readStream(r io.Reader, decode func([]byte) *envelope) (*envelope, error) {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 4096), 16<<20)
	var data bytes.Buffer
	for s.Scan() {
		line := s.Bytes()
		if len(line) == 0 {
			if result := decode(data.Bytes()); result != nil {
				return result, nil
			}
			data.Reset()
		} else if bytes.HasPrefix(line, []byte("data:")) {
			data.Write(line[5:])
			data.WriteByte('\n')
		}
	}
	if s.Err() == nil {
		if result := decode(data.Bytes()); result != nil {
			return result, nil
		}
	}
	return nil, errInvalid
}
