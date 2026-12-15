package twofa

import (
	"crypto/rand"
	"encoding/base32"
	"fmt"
	"sync"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

const totpPeriodSeconds = 30

var (
	otpReplayMu     sync.Mutex
	lastUsedOTPStep = make(map[string]int64)
)

// GenerateOTPSecret 生成 OTP 密钥
func GenerateOTPSecret() (string, error) {
	// 生成 20 字节随机密钥
	secret := make([]byte, 20)
	if _, err := rand.Read(secret); err != nil {
		return "", fmt.Errorf("generate random secret: %w", err)
	}

	// Base32 编码
	return base32.StdEncoding.EncodeToString(secret), nil
}

// GenerateQRCodeURL 生成二维码 URL
func GenerateQRCodeURL(secret, username, issuer string) (string, error) {
	// secret 是 base32 编码的字符串，需要先解码
	secretBytes, err := base32.StdEncoding.DecodeString(secret)
	if err != nil {
		return "", fmt.Errorf("decode base32 secret: %w", err)
	}

	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      issuer,
		AccountName: username,
		Secret:      secretBytes,
	})
	if err != nil {
		return "", fmt.Errorf("generate totp key: %w", err)
	}

	return key.URL(), nil
}

// ValidateOTPCode 验证 OTP 代码
func ValidateOTPCode(secret, code string) bool {
	_, ok := matchOTPCodeStep(secret, code, time.Now().UTC())
	return ok
}

func matchOTPCodeStep(secret, code string, now time.Time) (int64, bool) {
	baseStep := now.Unix() / totpPeriodSeconds
	opts := totp.ValidateOpts{
		Period:    totpPeriodSeconds,
		Skew:      0,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	}
	for _, offset := range []int64{0, -1, 1} {
		candidateStep := baseStep + offset
		if candidateStep < 0 {
			continue
		}
		ts := time.Unix(candidateStep*totpPeriodSeconds, 0).UTC()
		if ok, err := totp.ValidateCustom(code, secret, ts, opts); err == nil && ok {
			return candidateStep, true
		}
	}
	return 0, false
}

// ValidateAndConsumeOTPCode 验证 OTP 验证码并防止同一时间步或历史时间步重放。
func ValidateAndConsumeOTPCode(username, secret, code string) bool {
	return validateAndConsumeOTPCodeAt(username, secret, code, time.Now().UTC())
}

func validateAndConsumeOTPCodeAt(username, secret, code string, now time.Time) bool {
	step, ok := matchOTPCodeStep(secret, code, now)
	if !ok {
		return false
	}
	key := normalizeUserKey(username)
	otpReplayMu.Lock()
	defer otpReplayMu.Unlock()
	if lastStep, exists := lastUsedOTPStep[key]; exists && step <= lastStep {
		return false
	}
	lastUsedOTPStep[key] = step
	return true
}

// RecordOTPSetupStep 在绑定新 OTP 密钥成功后重置并记录当前已消费的时间步。
func RecordOTPSetupStep(username, secret, code string) {
	step, ok := matchOTPCodeStep(secret, code, time.Now().UTC())
	key := normalizeUserKey(username)
	otpReplayMu.Lock()
	defer otpReplayMu.Unlock()
	if ok {
		lastUsedOTPStep[key] = step
	} else {
		delete(lastUsedOTPStep, key)
	}
}

// ResetOTPReplayState 清除用户的 OTP 重放状态（禁用或重置 2FA 时调用）。
func ResetOTPReplayState(username string) {
	key := normalizeUserKey(username)
	otpReplayMu.Lock()
	delete(lastUsedOTPStep, key)
	otpReplayMu.Unlock()
}
