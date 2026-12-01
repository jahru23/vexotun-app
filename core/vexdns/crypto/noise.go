package crypto

import (
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"io"
	"time"

	"github.com/flynn/noise"
)

var (
	cipherSuite = noise.NewCipherSuite(noise.DH25519, noise.CipherChaChaPoly, noise.HashBLAKE2s)
	// dnsttPrologue keeps Noise_NK wire compatibility with standard dnstt-client and /etc/dnstt/server.key.
	dnsttPrologue = []byte("dnstt 2020-04-13")
)

type socket struct {
	recvPipe   *io.PipeReader
	sendCipher *noise.CipherState
	io.ReadWriteCloser
}

func newNoiseSocket(rwc io.ReadWriteCloser, recvCipher, sendCipher *noise.CipherState) *socket {
	pr, pw := io.Pipe()
	go func() {
		var closeErr error
		defer func() {
			_ = pw.CloseWithError(closeErr)
		}()
		for {
			msg, err := readNoiseFrame(rwc)
			if err != nil {
				closeErr = err
				return
			}
			plain, err := recvCipher.Decrypt(nil, nil, msg)
			if err != nil {
				closeErr = err
				return
			}
			if _, err := pw.Write(plain); err != nil {
				closeErr = err
				return
			}
		}
	}()
	return &socket{
		recvPipe:        pr,
		sendCipher:      sendCipher,
		ReadWriteCloser: rwc,
	}
}

func (s *socket) Read(p []byte) (int, error) {
	return s.recvPipe.Read(p)
}

func (s *socket) Write(p []byte) (int, error) {
	total := 0
	for len(p) > 0 {
		n := len(p)
		if n > 4096 {
			n = 4096
		}
		cipherMsg, err := s.sendCipher.Encrypt(nil, nil, p[:n])
		if err != nil {
			return total, err
		}
		if err := writeNoiseFrame(s.ReadWriteCloser, cipherMsg); err != nil {
			return total, err
		}
		total += n
		p = p[n:]
	}
	return total, nil
}

func readNoiseFrame(r io.Reader) ([]byte, error) {
	var length uint16
	if err := binary.Read(r, binary.BigEndian, &length); err != nil {
		return nil, err
	}
	msg := make([]byte, int(length))
	if _, err := io.ReadFull(r, msg); err != nil {
		if err == io.EOF {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, err
	}
	return msg, nil
}

func writeNoiseFrame(w io.Writer, msg []byte) error {
	if len(msg) > 0xffff {
		return errors.New("crypto: noise message exceeds 65535 bytes")
	}
	var hdr [2]byte
	binary.BigEndian.PutUint16(hdr[:], uint16(len(msg)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err := w.Write(msg)
	return err
}

func newNoiseConfig(pattern noise.HandshakePattern) noise.Config {
	return noise.Config{
		CipherSuite: cipherSuite,
		Pattern:     pattern,
		Prologue:    dnsttPrologue,
	}
}

// WrapClient runs the initiator Noise_NK handshake over rwc using serverPubkey.
func WrapClient(rwc io.ReadWriteCloser, serverPubkey []byte) (io.ReadWriteCloser, error) {
	return WrapClientWithAppLock(rwc, serverPubkey, nil)
}

// WrapClientWithAppLock runs Noise_IK when appPrivkey is non-empty, or Noise_NK otherwise.
func WrapClientWithAppLock(rwc io.ReadWriteCloser, serverPubkey, appPrivkey []byte) (io.ReadWriteCloser, error) {
	if len(serverPubkey) != KeyLen {
		return nil, errors.New("crypto: invalid server pubkey length")
	}
	pattern := noise.HandshakeNK
	useIK := false
	var staticKP noise.DHKey
	if len(appPrivkey) > 0 {
		if len(appPrivkey) != KeyLen {
			return nil, errors.New("crypto: invalid app privkey length")
		}
		appPub, err := PubkeyFromPrivkey(appPrivkey)
		if err != nil {
			return nil, err
		}
		pattern = noise.HandshakeIK
		useIK = true
		staticKP = noise.DHKey{Private: appPrivkey, Public: appPub}
	}

	cfg := newNoiseConfig(pattern)
	cfg.Initiator = true
	cfg.PeerStatic = serverPubkey
	if useIK {
		cfg.StaticKeypair = staticKP
	}
	hs, err := noise.NewHandshakeState(cfg)
	if err != nil {
		return nil, err
	}

	msg, _, _, err := hs.WriteMessage(nil, nil)
	if err != nil {
		return nil, err
	}
	if err := writeNoiseFrame(rwc, msg); err != nil {
		return nil, err
	}

	respMsg, err := readNoiseFrame(rwc)
	if err != nil {
		return nil, err
	}
	payload, sendCipher, recvCipher, err := hs.ReadMessage(nil, respMsg)
	if err != nil {
		return nil, err
	}
	if len(payload) != 0 {
		return nil, errors.New("crypto: unexpected server noise handshake payload")
	}
	if dc, ok := rwc.(interface{ SetDeadline(time.Time) error }); ok {
		_ = dc.SetDeadline(time.Time{})
	}
	return newNoiseSocket(rwc, recvCipher, sendCipher), nil
}

// WrapServer runs the responder Noise_NK handshake over rwc using serverPrivkey.
func WrapServer(rwc io.ReadWriteCloser, serverPrivkey []byte) (io.ReadWriteCloser, error) {
	return WrapServerWithAppLock(rwc, serverPrivkey, nil, false)
}

const (
	noiseNKMsg1Len = 48
	noiseIKMsg1Len = 96
)

// WrapServerWithAppLock accepts Noise_IK (verifying expectedAppPubkey) and optionally Noise_NK when strict is false.
func WrapServerWithAppLock(rwc io.ReadWriteCloser, serverPrivkey, expectedAppPubkey []byte, strict bool) (io.ReadWriteCloser, error) {
	pub, err := PubkeyFromPrivkey(serverPrivkey)
	if err != nil {
		return nil, err
	}

	reqMsg, err := readNoiseFrame(rwc)
	if err != nil {
		return nil, err
	}

	var pattern noise.HandshakePattern
	useIK := false
	switch len(reqMsg) {
	case noiseIKMsg1Len:
		pattern = noise.HandshakeIK
		useIK = true
	case noiseNKMsg1Len:
		if strict {
			return nil, errors.New("crypto: app lock requires Noise_IK client")
		}
		pattern = noise.HandshakeNK
	default:
		return nil, errors.New("crypto: unexpected noise handshake message length")
	}

	cfg := newNoiseConfig(pattern)
	cfg.Initiator = false
	cfg.StaticKeypair = noise.DHKey{
		Private: serverPrivkey,
		Public:  pub,
	}
	hs, err := noise.NewHandshakeState(cfg)
	if err != nil {
		return nil, err
	}

	payload, _, _, err := hs.ReadMessage(nil, reqMsg)
	if err != nil {
		return nil, err
	}
	if len(payload) != 0 {
		return nil, errors.New("crypto: unexpected client noise handshake payload")
	}
	if useIK && len(expectedAppPubkey) > 0 {
		if len(expectedAppPubkey) != KeyLen || subtle.ConstantTimeCompare(hs.PeerStatic(), expectedAppPubkey) != 1 {
			return nil, errors.New("crypto: app lock key mismatch")
		}
	}

	respMsg, recvCipher, sendCipher, err := hs.WriteMessage(nil, nil)
	if err != nil {
		return nil, err
	}
	if err := writeNoiseFrame(rwc, respMsg); err != nil {
		return nil, err
	}
	if dc, ok := rwc.(interface{ SetDeadline(time.Time) error }); ok {
		_ = dc.SetDeadline(time.Time{})
	}
	return newNoiseSocket(rwc, recvCipher, sendCipher), nil
}
