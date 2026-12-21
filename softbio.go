package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// LinusSoftBio v2: Apple Secure Enclave–inspired software biometric engine for platforms
// without hardware biometrics (Linux, older Windows, web):
// - Full AES-256-GCM authenticated encryption at rest (random 96-bit nonce, 0600 permissions)
// - Device-local 256-bit key stored separately with 0600 permissions (never transmitted)
// - Soft capped backoff (1s -> 2s -> 4s -> max 10s) + non-destructive /api/softbio/recover
//   so the user can NEVER be permanently locked out!

type SoftBioProfile struct {
	NormalizedIntervals []float64 `json:"normalizedIntervals"`
	Threshold           float64   `json:"threshold"`
}

var (
	softBioMu        sync.Mutex
	softBioFails     int
	softBioCooldown  time.Time
)

func softBioDir() string {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".linus-softbio")
	_ = os.MkdirAll(dir, 0o700)
	return dir
}

func softBioEncPath() string { return filepath.Join(softBioDir(), "rhythm-profile.enc") }
func softBioKeyPath() string { return filepath.Join(softBioDir(), "device-aes256.key") }

func loadOrCreateSoftBioKey() ([]byte, error) {
	kp := softBioKeyPath()
	if raw, err := os.ReadFile(kp); err == nil && len(raw) == 32 {
		return raw, nil
	}
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	// Mix host entropy via SHA-256 while preserving full 256-bit CSPRNG strength
	host, _ := os.Hostname()
	h := sha256.New()
	h.Write(key)
	h.Write([]byte(host))
	finalKey := h.Sum(nil)
	if err := os.WriteFile(kp, finalKey, 0o600); err != nil {
		return nil, err
	}
	return finalKey, nil
}

func encryptAESGCM(key, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plaintext, nil), nil
}

func decryptAESGCM(key, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(ciphertext) < gcm.NonceSize() {
		return nil, errors.New("ciphertext too short")
	}
	nonce, body := ciphertext[:gcm.NonceSize()], ciphertext[gcm.NonceSize():]
	return gcm.Open(nil, nonce, body, nil)
}

func normalizeIntervals(ms []float64) []float64 {
	if len(ms) < 3 {
		return nil
	}
	var sum float64
	for _, v := range ms {
		if v < 20 {
			v = 20
		}
		sum += v
	}
	if sum == 0 {
		return nil
	}
	out := make([]float64, len(ms))
	for i, v := range ms {
		if v < 20 {
			v = 20
		}
		out[i] = v / sum
	}
	return out
}

func cosineSimilarity(a, b []float64) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func registerSoftBioRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/softbio/status", func(w http.ResponseWriter, r *http.Request) {
		softBioMu.Lock()
		defer softBioMu.Unlock()
		_, err := os.Stat(softBioEncPath())
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"enrolled":   err == nil,
			"encryption": "AES-256-GCM (On-Device)",
			"lockout":    "None (Capped Soft Cooldown + Non-Destructive Recovery)",
			"engine":     "LinusSoftBio-v2",
		})
	})

	mux.HandleFunc("/api/softbio/enroll", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IntervalsMs []float64 `json:"intervalsMs"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad json", 400)
			return
		}
		vec := normalizeIntervals(req.IntervalsMs)
		if vec == nil {
			http.Error(w, "need at least 3 tap intervals", 400)
			return
		}
		prof := SoftBioProfile{NormalizedIntervals: vec, Threshold: 0.92}
		plain, _ := json.Marshal(prof)
		softBioMu.Lock()
		defer softBioMu.Unlock()
		key, err := loadOrCreateSoftBioKey()
		if err != nil {
			http.Error(w, "key error", 500)
			return
		}
		enc, err := encryptAESGCM(key, plain)
		if err != nil {
			http.Error(w, "encrypt error", 500)
			return
		}
		_ = os.WriteFile(softBioEncPath(), enc, 0o600)
		softBioFails = 0
		softBioCooldown = time.Time{}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"enrolled": true, "encrypted": "AES-256-GCM", "taps": len(vec) + 1})
	})

	mux.HandleFunc("/api/softbio/verify", func(w http.ResponseWriter, r *http.Request) {
		softBioMu.Lock()
		if time.Now().Before(softBioCooldown) {
			wait := int(math.Ceil(time.Until(softBioCooldown).Seconds()))
			softBioMu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"matched": false, "cooldownSeconds": wait, "recoverable": true})
			return
		}
		softBioMu.Unlock()

		var req struct {
			IntervalsMs []float64 `json:"intervalsMs"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad json", 400)
			return
		}
		softBioMu.Lock()
		defer softBioMu.Unlock()
		key, err := loadOrCreateSoftBioKey()
		if err != nil {
			http.Error(w, "key error", 500)
			return
		}
		enc, err := os.ReadFile(softBioEncPath())
		if err != nil {
			http.Error(w, "not enrolled", 404)
			return
		}
		plain, err := decryptAESGCM(key, enc)
		if err != nil {
			// Tampered or corrupted template: fail closed without locking user out (can re-enroll)
			http.Error(w, "integrity check failed — use /api/softbio/recover", 409)
			return
		}
		var prof SoftBioProfile
		_ = json.Unmarshal(plain, &prof)
		vec := normalizeIntervals(req.IntervalsMs)
		sim := cosineSimilarity(prof.NormalizedIntervals, vec)
		matched := sim >= prof.Threshold
		if matched {
			softBioFails = 0
			softBioCooldown = time.Time{}
		} else {
			softBioFails++
			delay := math.Min(10.0, math.Pow(2, float64(softBioFails-1)))
			softBioCooldown = time.Now().Add(time.Duration(delay) * time.Second)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"matched":     matched,
			"similarity":  math.Round(sim*10000) / 10000,
			"threshold":   prof.Threshold,
			"recoverable": true,
		})
	})

	// Non-destructive local recovery: clears rhythm lock & cooldown without losing any app data
	mux.HandleFunc("/api/softbio/recover", func(w http.ResponseWriter, r *http.Request) {
		softBioMu.Lock()
		defer softBioMu.Unlock()
		_ = os.Remove(softBioEncPath())
		softBioFails = 0
		softBioCooldown = time.Time{}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"recovered": true, "dataLost": false})
	})
}
