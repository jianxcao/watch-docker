package twofa

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/jianxcao/watch-docker/backend/internal/config"
)

func normalizeUserKey(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

func lookupUserConfig(users map[string]config.TwoFAUserConfig, username string) (config.TwoFAUserConfig, bool) {
	if users == nil {
		return config.TwoFAUserConfig{}, false
	}
	if userCfg, exists := users[username]; exists {
		return userCfg, true
	}
	lowerKey := normalizeUserKey(username)
	if lowerKey != username {
		if userCfg, exists := users[lowerKey]; exists {
			return userCfg, true
		}
	}
	return config.TwoFAUserConfig{}, false
}

func decodeUserConfig(userCfg config.TwoFAUserConfig) (*UserTwoFAConfig, error) {
	result := &UserTwoFAConfig{
		Method:    TwoFAMethod(userCfg.Method),
		OTPSecret: userCfg.OTPSecret,
	}

	if len(userCfg.WebAuthnCredentials) > 0 {
		result.WebAuthnCredentials = make([]WebAuthnCredentialWithRPID, 0, len(userCfg.WebAuthnCredentials))
		for _, credStr := range userCfg.WebAuthnCredentials {
			credData, err := base64.StdEncoding.DecodeString(credStr)
			if err != nil {
				return nil, fmt.Errorf("decode base64 credential: %w", err)
			}

			var credWithRPID WebAuthnCredentialWithRPID
			if err := json.Unmarshal(credData, &credWithRPID); err != nil {
				continue
			}
			result.WebAuthnCredentials = append(result.WebAuthnCredentials, credWithRPID)
		}
	}

	switch result.Method {
	case MethodOTP:
		result.IsSetup = result.OTPSecret != ""
	case MethodWebAuthn:
		result.IsSetup = len(result.WebAuthnCredentials) > 0
	default:
		result.IsSetup = false
	}

	return result, nil
}

func encodeCredentials(creds []WebAuthnCredentialWithRPID) ([]string, error) {
	if len(creds) == 0 {
		return nil, nil
	}
	credStrings := make([]string, 0, len(creds))
	for _, credWithRPID := range creds {
		credWithRPID.RPID = strings.ToLower(strings.TrimSpace(credWithRPID.RPID))
		data, err := json.Marshal(credWithRPID)
		if err != nil {
			return nil, fmt.Errorf("marshal webauthn credential: %w", err)
		}
		credStrings = append(credStrings, base64.StdEncoding.EncodeToString(data))
	}
	return credStrings, nil
}

// GetUserConfig 获取用户二次验证配置（读取线程安全的深拷贝配置，兼容 Viper 加载后的小写键）
func GetUserConfig(username string) (*UserTwoFAConfig, error) {
	cfg := config.Get()

	userCfg, exists := lookupUserConfig(cfg.TwoFAConfig.Users, username)
	if !exists {
		return &UserTwoFAConfig{
			IsSetup: false,
		}, nil
	}

	return decodeUserConfig(userCfg)
}

// SaveUserConfig 线程安全地更新并持久化用户二次验证配置（统一按小写规范化键存储）
func SaveUserConfig(username string, userConfig *UserTwoFAConfig) error {
	credStrings, err := encodeCredentials(userConfig.WebAuthnCredentials)
	if err != nil {
		return err
	}

	configUserCfg := config.TwoFAUserConfig{
		Method:              string(userConfig.Method),
		OTPSecret:           userConfig.OTPSecret,
		WebAuthnCredentials: credStrings,
	}

	normKey := normalizeUserKey(username)
	return config.Update(func(cfg *config.Config) error {
		if cfg.TwoFAConfig.Users == nil {
			cfg.TwoFAConfig.Users = make(map[string]config.TwoFAUserConfig)
		}
		if normKey != username {
			delete(cfg.TwoFAConfig.Users, username)
		}
		if !userConfig.IsSetup && userConfig.Method == "" && userConfig.OTPSecret == "" && len(credStrings) == 0 {
			delete(cfg.TwoFAConfig.Users, normKey)
		} else {
			cfg.TwoFAConfig.Users[normKey] = configUserCfg
		}
		return nil
	})
}

// AppendWebAuthnCredential 在单次配置更新事务中原子追加 WebAuthn 凭据并清理旧 OTP 密钥
func AppendWebAuthnCredential(username string, cred WebAuthnCredentialWithRPID) error {
	cred.RPID = strings.ToLower(strings.TrimSpace(cred.RPID))
	normKey := normalizeUserKey(username)
	return config.Update(func(cfg *config.Config) error {
		if cfg.TwoFAConfig.Users == nil {
			cfg.TwoFAConfig.Users = make(map[string]config.TwoFAUserConfig)
		}
		existingCfg, exists := lookupUserConfig(cfg.TwoFAConfig.Users, username)
		var decoded *UserTwoFAConfig
		var err error
		if exists {
			decoded, err = decodeUserConfig(existingCfg)
			if err != nil {
				return err
			}
		} else {
			decoded = &UserTwoFAConfig{}
		}
		decoded.Method = MethodWebAuthn
		decoded.OTPSecret = ""
		decoded.WebAuthnCredentials = append(decoded.WebAuthnCredentials, cred)
		decoded.IsSetup = true

		credStrings, err := encodeCredentials(decoded.WebAuthnCredentials)
		if err != nil {
			return err
		}
		if normKey != username {
			delete(cfg.TwoFAConfig.Users, username)
		}
		cfg.TwoFAConfig.Users[normKey] = config.TwoFAUserConfig{
			Method:              string(MethodWebAuthn),
			OTPSecret:           "",
			WebAuthnCredentials: credStrings,
		}
		return nil
	})
}

// UpdateWebAuthnCredentialSignCount 在登录成功后持久化最新 SignCount
func UpdateWebAuthnCredentialSignCount(username, rpid string, credID []byte, signCount uint32) error {
	normKey := normalizeUserKey(username)
	return config.Update(func(cfg *config.Config) error {
		existingCfg, exists := lookupUserConfig(cfg.TwoFAConfig.Users, username)
		if !exists {
			return nil
		}
		decoded, err := decodeUserConfig(existingCfg)
		if err != nil {
			return err
		}
		updated := false
		for i := range decoded.WebAuthnCredentials {
			if strings.EqualFold(decoded.WebAuthnCredentials[i].RPID, rpid) &&
				bytes.Equal(decoded.WebAuthnCredentials[i].Credential.ID, credID) {
				decoded.WebAuthnCredentials[i].Credential.Authenticator.SignCount = signCount
				updated = true
				break
			}
		}
		if !updated {
			return nil
		}
		credStrings, err := encodeCredentials(decoded.WebAuthnCredentials)
		if err != nil {
			return err
		}
		if normKey != username {
			delete(cfg.TwoFAConfig.Users, username)
		}
		cfg.TwoFAConfig.Users[normKey] = config.TwoFAUserConfig{
			Method:              existingCfg.Method,
			OTPSecret:           existingCfg.OTPSecret,
			WebAuthnCredentials: credStrings,
		}
		return nil
	})
}

// IsUserSetup 检查用户是否已设置二次验证
func IsUserSetup(username string) (bool, error) {
	userConfig, err := GetUserConfig(username)
	if err != nil {
		return false, err
	}
	return userConfig.IsSetup, nil
}

// GetUserCredentialsForRPID 获取用户在特定域名下的 WebAuthn 凭据
func GetUserCredentialsForRPID(username, rpid string) ([]webauthn.Credential, error) {
	userConfig, err := GetUserConfig(username)
	if err != nil {
		return nil, err
	}

	var credentials []webauthn.Credential
	for _, credWithRPID := range userConfig.WebAuthnCredentials {
		if strings.EqualFold(credWithRPID.RPID, rpid) {
			credentials = append(credentials, credWithRPID.Credential)
		}
	}

	return credentials, nil
}

// IsUserSetupForMethod 检查用户是否为特定方法和域名设置了二次验证
func IsUserSetupForMethod(username string, method TwoFAMethod, rpid string) (bool, error) {
	userConfig, err := GetUserConfig(username)
	if err != nil {
		return false, err
	}

	if userConfig.Method != method {
		return false, nil
	}

	switch method {
	case MethodOTP:
		return userConfig.OTPSecret != "", nil
	case MethodWebAuthn:
		for _, credWithRPID := range userConfig.WebAuthnCredentials {
			if strings.EqualFold(credWithRPID.RPID, rpid) {
				return true, nil
			}
		}
		return false, nil
	default:
		return false, nil
	}
}
