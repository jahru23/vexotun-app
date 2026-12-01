package crypto

import "sync"

const defaultAppLockPrivHex = "48c1df872d07b5b9befa322a983365e94dc6832abb2ed691741aedc9fffca574"

var (
	appLockOnce    sync.Once
	appLockPrivKey []byte
	appLockPubKey  []byte
)

func initDefaultAppLock() {
	appLockOnce.Do(func() {
		priv, err := DecodeKey(defaultAppLockPrivHex)
		if err != nil {
			panic(err)
		}
		pub, err := PubkeyFromPrivkey(priv)
		if err != nil {
			panic(err)
		}
		appLockPrivKey = priv
		appLockPubKey = pub
	})
}

// DefaultAppLockPrivkey returns a copy of VexoTun's built-in Noise_IK client static private key.
func DefaultAppLockPrivkey() []byte {
	initDefaultAppLock()
	out := make([]byte, len(appLockPrivKey))
	copy(out, appLockPrivKey)
	return out
}

// DefaultAppLockPubkey returns a copy of VexoTun's built-in Noise_IK client static public key.
func DefaultAppLockPubkey() []byte {
	initDefaultAppLock()
	out := make([]byte, len(appLockPubKey))
	copy(out, appLockPubKey)
	return out
}
