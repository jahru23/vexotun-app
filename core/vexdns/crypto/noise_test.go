package crypto

import (
	"bytes"
	"io"
	"net"
	"testing"
)

func TestNoiseRoundtrip(t *testing.T) {
	priv, err := GeneratePrivkey()
	if err != nil {
		t.Fatalf("GeneratePrivkey: %v", err)
	}
	pub, err := PubkeyFromPrivkey(priv)
	if err != nil {
		t.Fatalf("PubkeyFromPrivkey: %v", err)
	}

	cConn, sConn := net.Pipe()
	errCh := make(chan error, 1)
	go func() {
		srv, err := WrapServer(sConn, priv)
		if err != nil {
			errCh <- err
			return
		}
		defer srv.Close()
		buf := make([]byte, 64)
		n, err := srv.Read(buf)
		if err != nil {
			errCh <- err
			return
		}
		_, err = srv.Write(bytes.ToUpper(buf[:n]))
		errCh <- err
	}()

	cli, err := WrapClient(cConn, pub)
	if err != nil {
		t.Fatalf("WrapClient: %v", err)
	}
	defer cli.Close()

	if _, err := cli.Write([]byte("vexdns-secret-hello")); err != nil {
		t.Fatalf("cli.Write: %v", err)
	}
	buf := make([]byte, 64)
	n, err := io.ReadAtLeast(cli, buf, 19)
	if err != nil {
		t.Fatalf("cli.Read: %v", err)
	}
	if string(buf[:n]) != "VEXDNS-SECRET-HELLO" {
		t.Fatalf("got %q want VEXDNS-SECRET-HELLO", string(buf[:n]))
	}
	if err := <-errCh; err != nil {
		t.Fatalf("server error: %v", err)
	}
}

func TestNoiseAppLockStrictAndCompat(t *testing.T) {
	priv, err := GeneratePrivkey()
	if err != nil {
		t.Fatalf("GeneratePrivkey: %v", err)
	}
	pub, err := PubkeyFromPrivkey(priv)
	if err != nil {
		t.Fatalf("PubkeyFromPrivkey: %v", err)
	}
	appPriv := DefaultAppLockPrivkey()
	appPub := DefaultAppLockPubkey()

	// 1. Noise_IK with matching key succeeds under strict=true.
	cConn, sConn := net.Pipe()
	errCh := make(chan error, 1)
	go func() {
		srv, err := WrapServerWithAppLock(sConn, priv, appPub, true)
		if err != nil {
			_ = sConn.Close()
			errCh <- err
			return
		}
		defer srv.Close()
		buf := make([]byte, 16)
		n, err := srv.Read(buf)
		if err != nil {
			errCh <- err
			return
		}
		_, err = srv.Write(buf[:n])
		errCh <- err
	}()
	cli, err := WrapClientWithAppLock(cConn, pub, appPriv)
	if err != nil {
		t.Fatalf("WrapClientWithAppLock(IK): %v", err)
	}
	if _, err := cli.Write([]byte("ping")); err != nil {
		t.Fatalf("cli.Write: %v", err)
	}
	buf := make([]byte, 16)
	if _, err := io.ReadAtLeast(cli, buf, 4); err != nil {
		t.Fatalf("cli.Read: %v", err)
	}
	_ = cli.Close()
	if err := <-errCh; err != nil {
		t.Fatalf("server IK error: %v", err)
	}

	// 2. Noise_NK rejected under strict=true.
	cConn2, sConn2 := net.Pipe()
	errCh2 := make(chan error, 1)
	go func() {
		_, err := WrapServerWithAppLock(sConn2, priv, appPub, true)
		_ = sConn2.Close()
		errCh2 <- err
	}()
	if _, err := WrapClient(cConn2, pub); err == nil {
		t.Fatal("expected WrapClient(NK) to fail under strict app lock")
	}
	if err := <-errCh2; err == nil {
		t.Fatal("expected server error for NK under strict app lock")
	}

	// 3. Wrong Noise_IK key rejected under strict=true.
	wrongPriv, err := GeneratePrivkey()
	if err != nil {
		t.Fatalf("GeneratePrivkey: %v", err)
	}
	cConn3, sConn3 := net.Pipe()
	errCh3 := make(chan error, 1)
	go func() {
		_, err := WrapServerWithAppLock(sConn3, priv, appPub, true)
		_ = sConn3.Close()
		errCh3 <- err
	}()
	if _, err := WrapClientWithAppLock(cConn3, pub, wrongPriv); err == nil {
		t.Fatal("expected wrong IK key to fail")
	}
	if err := <-errCh3; err == nil {
		t.Fatal("expected server error for wrong IK key")
	}
}
