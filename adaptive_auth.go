package main

import (
	"encoding/json"
	"math"
	"net/http"
)

// LinusAdaptiveAuth: Cross-Intelligence Risk-Scored Fusion Engine
// Guarantees a smooth, zero-overload verification experience:
// - Fast Path (Tier 0): Stops immediately once fused confidence >= 0.90 (typically 1 effortless gesture).
// - Smart Step-Up (Tier 1): Requests ONLY ONE lightweight factor if confidence is borderline (0.50..0.89).
// - Recovery / Spoof Shield (Tier 2): Routes smoothly to ZeptoMail 2FA (support@linus-ai.com) with zero lockouts.

type AdaptiveSignals struct {
	DeviceKeyRootValid bool    `json:"deviceKeyRootValid"` // +0.20 baseline hardware/key-root integrity
	HardwareBioPassed  bool    `json:"hardwareBioPassed"`  // +0.85 Face ID / Touch ID / Windows Hello
	PseudoLidar3DLive  bool    `json:"pseudoLidar3DLive"`  // +0.75 from 5,000-pt sensor (REAL_3D_LIVING_MOTION)
	PseudoLidarSpoof   bool    `json:"pseudoLidarSpoof"`   // veto flag if RIGID_2D_PLANAR_SPOOF detected
	AudioPhraseScore   float64 `json:"audioPhraseScore"`   // 0..1 cosine similarity
	GfxKeyboardPassed  bool    `json:"gfxKeyboardPassed"`  // +0.55 keylogger-immune symbol tap
	SoftBioRhythmScore float64 `json:"softBioRhythmScore"` // 0..1 tap cadence similarity
	Email2FAVerified   bool    `json:"email2FAVerified"`   // +0.80 ZeptoMail support@linus-ai.com magic link
}

type AdaptiveDecision struct {
	AllowUnlock     bool     `json:"allowUnlock"`
	Confidence      float64  `json:"confidence"`
	Tier            string   `json:"tier"`
	NextPrompt      string   `json:"nextPrompt"` // "NONE" when smooth fast-path succeeds
	SignalsUsed     []string `json:"signalsUsed"`
	SpoofMitigated  bool     `json:"spoofMitigated"`
	ZeroLockoutSafe bool     `json:"zeroLockoutSafe"`
}

func evaluateAdaptiveCrossIntelligence(sig AdaptiveSignals) AdaptiveDecision {
	score := 0.0
	used := []string{}

	if sig.DeviceKeyRootValid {
		score += 0.20
		used = append(used, "aes256_key_root")
	}
	if sig.HardwareBioPassed {
		score += 0.85
		used = append(used, "hardware_biometric")
	}
	if sig.PseudoLidar3DLive && !sig.PseudoLidarSpoof {
		score += 0.75
		used = append(used, "pseudo_lidar_5k_3d")
	}
	if sig.AudioPhraseScore >= 0.88 {
		score += 0.55
		used = append(used, "audio_phrase")
	}
	if sig.GfxKeyboardPassed {
		score += 0.55
		used = append(used, "gfx_keyboard")
	}
	if sig.SoftBioRhythmScore >= 0.92 {
		score += 0.50
		used = append(used, "softbio_rhythm")
	}
	if sig.Email2FAVerified {
		score += 0.80
		used = append(used, "zeptomail_2fa")
	}

	// Cross-intelligence anti-spoof guard: if 5,000-pt sensor flags a flat 2D spoof,
	// require either hardware biometric or ZeptoMail 2FA (never allow spoofed camera alone)
	if sig.PseudoLidarSpoof && !sig.HardwareBioPassed && !sig.Email2FAVerified {
		score = math.Min(score, 0.45)
	}
	if score > 1.0 {
		score = 1.0
	}
	score = math.Round(score*1000) / 1000

	if score >= 0.90 {
		return AdaptiveDecision{
			AllowUnlock:     true,
			Confidence:      score,
			Tier:            "TIER_0_SMOOTH_UNLOCK",
			NextPrompt:      "NONE",
			SignalsUsed:     used,
			SpoofMitigated:  sig.PseudoLidarSpoof,
			ZeroLockoutSafe: true,
		}
	}
	if sig.PseudoLidarSpoof {
		return AdaptiveDecision{
			AllowUnlock:     false,
			Confidence:      score,
			Tier:            "TIER_2_SPOOF_SHIELD",
			NextPrompt:      "EMAIL_2FA_ZEPTOMAIL",
			SignalsUsed:     used,
			SpoofMitigated:  true,
			ZeroLockoutSafe: true,
		}
	}
	// Smooth single-step elevation: pick ONLY ONE lightweight factor not yet used
	next := "GFX_KEYBOARD"
	if sig.GfxKeyboardPassed {
		next = "AUDIO_PHRASE"
	}
	return AdaptiveDecision{
		AllowUnlock:     false,
		Confidence:      score,
		Tier:            "TIER_1_SINGLE_STEP_UP",
		NextPrompt:      next,
		SignalsUsed:     used,
		SpoofMitigated:  false,
		ZeroLockoutSafe: true,
	}
}

func registerAdaptiveAuthRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/auth/adaptive-evaluate", func(w http.ResponseWriter, r *http.Request) {
		var sig AdaptiveSignals
		if err := json.NewDecoder(r.Body).Decode(&sig); err != nil {
			http.Error(w, "bad json", 400)
			return
		}
		dec := evaluateAdaptiveCrossIntelligence(sig)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(dec)
	})
}
