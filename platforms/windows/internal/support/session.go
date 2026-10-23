package support

import (
	"context"
	"encoding/json"
	"time"
)

// RunDevice never executes a command before writing the complete plaintext
// command to its local audit. Only validated schema-closed results leave it.
func RunDevice(ctx context.Context, t *Transport, c Credentials, e *Engine) error {
	if e == nil || e.Audit == nil {
		return ErrUnavailable
	}
	incoming, err := NewCipher(c, "commands")
	if err != nil {
		return err
	}
	outgoing, err := NewCipher(c, "results")
	if err != nil {
		return err
	}
	var ack uint64
	for {
		p, err := t.Receive(ctx, ack)
		if err != nil {
			return err
		}
		if err = e.Audit.Append("incoming_packet", packetMetadata(p)); err != nil {
			return err
		}
		data, err := incoming.Open(p)
		if err != nil {
			e.Audit.Append("packet_rejected", Result{Status: "denied"})
			return err
		}
		response, err := e.Execute(ctx, data)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(response)
		if err != nil {
			return ErrProtocol
		}
		packet, err := outgoing.Seal(raw)
		if err != nil {
			return err
		}
		// Log exactly the serialized application payload before transmission.
		// Ciphertext stays on the wire; users can inspect every exported field.
		if err = e.Audit.Append("outgoing", struct {
			Packet  any             `json:"packet"`
			Payload json.RawMessage `json:"payload"`
		}{packetMetadata(packet), raw}); err != nil {
			return err
		}
		if err = t.Send(ctx, packet); err != nil {
			return err
		}
		if err = e.Audit.Append("sent", packetMetadata(packet)); err != nil {
			return err
		}
		ack = p.Sequence
	}
}

func packetMetadata(packet Packet) any {
	return struct {
		Sequence       uint64 `json:"sequence"`
		EncryptedBytes int    `json:"encrypted_bytes"`
	}{packet.Sequence, len(packet.Ciphertext)}
}

type Doctor struct {
	transport     *Transport
	send, receive *Cipher
	sequence, ack uint64
}

func NewDoctor(t *Transport, c Credentials) (*Doctor, error) {
	s, e := NewCipher(c, "commands")
	if e != nil {
		return nil, e
	}
	r, e := NewCipher(c, "results")
	return &Doctor{transport: t, send: s, receive: r}, e
}
func (d *Doctor) Call(ctx context.Context, tool string, args Arguments) (Response, error) {
	d.sequence++
	data, _ := json.Marshal(Command{d.sequence, tool, args})
	p, e := d.send.Seal(data)
	if e != nil {
		return Response{}, e
	}
	if e = d.transport.Send(ctx, p); e != nil {
		return Response{}, e
	}
	p, e = d.transport.Receive(ctx, d.ack)
	if e != nil {
		return Response{}, e
	}
	data, e = d.receive.Open(p)
	if e != nil {
		return Response{}, e
	}
	var r Response
	if strict(data, &r) != nil || r.ID != d.sequence {
		return Response{}, ErrProtocol
	}
	if (tool != "log_read" && len(r.Logs) != 0) || !validLogPage(r.Logs) {
		return Response{}, ErrProtocol
	}
	d.ack = p.Sequence
	return r, nil
}
func SessionContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, 30*time.Minute)
}
