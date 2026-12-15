package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jianxcao/watch-docker/backend/internal/auth"
	"github.com/jianxcao/watch-docker/backend/internal/conf"
	"github.com/jianxcao/watch-docker/backend/internal/config"
	"github.com/jianxcao/watch-docker/backend/internal/dockercli"
	"github.com/pquerna/otp/totp"
	"go.uber.org/zap"
)

func setupTwoFATestServer(t *testing.T) (*gin.Engine, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	dir := t.TempDir()
	original := conf.EnvCfg
	testEnv := *original
	conf.EnvCfg = &testEnv
	t.Cleanup(func() {
		conf.EnvCfg = original
	})
	origCfg := config.Get()
	t.Cleanup(func() {
		if origCfg != nil {
			config.SetGlobal(origCfg)
		}
	})
	t.Setenv("JWT_SECRET", "0123456789abcdef0123456789abcdef")

	conf.EnvCfg.CONFIG_PATH = dir
	conf.EnvCfg.CONFIG_FILE = "config.yaml"
	conf.EnvCfg.USER_NAME = "tester"
	conf.EnvCfg.USER_PASSWORD = "secret-password"
	conf.EnvCfg.IS_SECONDARY_VERIFICATION = true

	if _, err := config.Load(filepath.Join(dir, "config.yaml")); err != nil {
		t.Fatalf("load temp config: %v", err)
	}

	s := &Server{logger: zap.NewNop()}
	r := gin.New()
	twofaGroup := r.Group("/api/v1/2fa")
	twofaGroup.Use(auth.TempTokenMiddleware())
	{
		twofaGroup.POST("/setup/otp/init", s.handleOTPSetupInit())
		twofaGroup.POST("/setup/otp/verify", s.handleOTPSetupVerify())
		twofaGroup.POST("/setup/webauthn/begin", s.handleWebAuthnRegisterBegin())
	}
	return r, "tester"
}

func doTwoFARequest(r *gin.Engine, method, path, token string, body any) *httptest.ResponseRecorder {
	var reqBody []byte
	if body != nil {
		reqBody, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	req.Host = "localhost:8080"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestTwoFASetupAndTempTokenOverwriteProtection(t *testing.T) {
	r, username := setupTwoFATestServer(t)

	tempToken, err := auth.GenerateTempToken(username)
	if err != nil {
		t.Fatalf("generate temp token: %v", err)
	}

	// 1. Verify OTP setup using an uninitialized secret is rejected
	badVerify := doTwoFARequest(r, http.MethodPost, "/api/v1/2fa/setup/otp/verify", tempToken, map[string]string{
		"secret": "JBSWY3DPEHPK3PXP",
		"code":   "000000",
	})
	if badVerify.Code != http.StatusOK {
		t.Fatalf("expected 200 error response, got %d", badVerify.Code)
	}
	var badRes BaseRes
	if err := json.Unmarshal(badVerify.Body.Bytes(), &badRes); err != nil {
		t.Fatalf("decode bad verify: %v", err)
	}
	if badRes.Code != CodeBadRequest {
		t.Fatalf("expected CodeBadRequest for uninitialized secret, got %d", badRes.Code)
	}

	// 2. First-time OTP setup via tempToken succeeds
	initRec := doTwoFARequest(r, http.MethodPost, "/api/v1/2fa/setup/otp/init", tempToken, nil)
	if initRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on initial setup/otp/init, got %d (%s)", initRec.Code, initRec.Body.String())
	}
	var initResp struct {
		Code int `json:"code"`
		Data struct {
			Secret string `json:"secret"`
		} `json:"data"`
	}
	if err := json.Unmarshal(initRec.Body.Bytes(), &initResp); err != nil {
		t.Fatalf("decode init resp: %v", err)
	}
	if initResp.Code != SUCCESS || initResp.Data.Secret == "" {
		t.Fatalf("expected otp init success with secret, got %+v", initResp)
	}

	otpCode, err := totp.GenerateCode(initResp.Data.Secret, time.Now())
	if err != nil {
		t.Fatalf("generate totp code: %v", err)
	}

	verifyRec := doTwoFARequest(r, http.MethodPost, "/api/v1/2fa/setup/otp/verify", tempToken, map[string]string{
		"secret": initResp.Data.Secret,
		"code":   otpCode,
	})
	if verifyRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on verify, got %d", verifyRec.Code)
	}
	var verifyResp struct {
		Code int `json:"code"`
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(verifyRec.Body.Bytes(), &verifyResp); err != nil {
		t.Fatalf("decode verify resp: %v", err)
	}
	if verifyResp.Code != SUCCESS || verifyResp.Data.Token == "" {
		t.Fatalf("expected full access token after setup verify, got %+v", verifyResp)
	}

	// 3. Once 2FA is configured, a second setup attempt using a tempToken MUST be blocked
	secondTemp, err := auth.GenerateTempToken(username)
	if err != nil {
		t.Fatalf("generate second temp token: %v", err)
	}
	blockedInit := doTwoFARequest(r, http.MethodPost, "/api/v1/2fa/setup/otp/init", secondTemp, nil)
	if blockedInit.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when re-initializing OTP with tempToken after setup, got %d (%s)", blockedInit.Code, blockedInit.Body.String())
	}

	blockedVerify := doTwoFARequest(r, http.MethodPost, "/api/v1/2fa/setup/otp/verify", secondTemp, map[string]string{
		"secret": initResp.Data.Secret,
		"code":   otpCode,
	})
	if blockedVerify.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when verifying OTP setup with tempToken after setup, got %d", blockedVerify.Code)
	}

	blockedWebAuthn := doTwoFARequest(r, http.MethodPost, "/api/v1/2fa/setup/webauthn/begin", secondTemp, nil)
	if blockedWebAuthn.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when beginning WebAuthn setup with tempToken after setup, got %d", blockedWebAuthn.Code)
	}

	// 4. Full-access JWT is allowed to reconfigure 2FA
	fullInit := doTwoFARequest(r, http.MethodPost, "/api/v1/2fa/setup/otp/init", verifyResp.Data.Token, nil)
	if fullInit.Code != http.StatusOK {
		t.Fatalf("expected 200 when reconfiguring OTP with full token, got %d (%s)", fullInit.Code, fullInit.Body.String())
	}
}

func TestExtractRPIDAndOriginBareIPv6(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		host       string
		originHdr  string
		wantRPID   string
		wantOrigin string
	}{
		{"[::1]", "", "::1", "http://[::1]"},
		{"[::1]:8080", "", "::1", "http://[::1]:8080"},
		{"[::1]", "http://[::1]", "::1", "http://[::1]"},
		{"localhost:8080", "https://localhost:8080", "localhost", "https://localhost:8080"},
	}

	for _, tc := range cases {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = tc.host
		if tc.originHdr != "" {
			req.Header.Set("Origin", tc.originHdr)
		}
		c.Request = req

		gotRPID, gotOrigin := extractRPIDAndOrigin(c)
		if gotRPID != tc.wantRPID || gotOrigin != tc.wantOrigin {
			t.Fatalf("host=%q origin=%q: got (%q, %q), want (%q, %q)", tc.host, tc.originHdr, gotRPID, gotOrigin, tc.wantRPID, tc.wantOrigin)
		}
	}
}

func TestExtractValidatedRPIDAndOriginSecurityAndProxy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	original := conf.EnvCfg
	testEnv := *original
	conf.EnvCfg = &testEnv
	t.Cleanup(func() {
		conf.EnvCfg = original
	})

	makeCtx := func(host, origin string) *gin.Context {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.Host = host
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		c.Request = req
		return c
	}

	// 1. 子域 Origin 不可绕过 RPOrigins 校验
	conf.EnvCfg.TWOFA_ALLOWED_DOMAINS = "example.com"
	if _, _, ok := extractValidatedRPIDAndOrigin(makeCtx("example.com", "https://sub.example.com")); ok {
		t.Fatalf("expected untrusted subdomain Origin to be rejected")
	}

	// 2. 非 http/https 或含 userinfo 的 Origin 必须拒绝
	if _, _, ok := extractValidatedRPIDAndOrigin(makeCtx("example.com", "https://user@example.com")); ok {
		t.Fatalf("expected userinfo Origin to be rejected")
	}
	if _, _, ok := extractValidatedRPIDAndOrigin(makeCtx("example.com", "javascript://example.com")); ok {
		t.Fatalf("expected non-http(s) Origin to be rejected")
	}

	// 3. 反向代理场景下 TWOFA_ALLOWED_DOMAINS 允许的外部 Origin 应保留真实域名作为 RPID 与 Origin
	conf.EnvCfg.TWOFA_ALLOWED_DOMAINS = "docker.example.com"
	rpid, origin, ok := extractValidatedRPIDAndOrigin(makeCtx("127.0.0.1:8080", "https://docker.example.com"))
	if !ok || rpid != "docker.example.com" || origin != "https://docker.example.com" {
		t.Fatalf("expected whitelisted proxy origin preserved, got (%q, %q, ok=%v)", rpid, origin, ok)
	}

	// 4. GET /2fa/status 无 Origin 时，在可信代理场景下遵循 X-Forwarded-Host 推导 RPID 与 Origin
	conf.EnvCfg.TRUSTED_PROXIES = "127.0.0.1"
	conf.EnvCfg.TWOFA_ALLOWED_DOMAINS = "docker.example.com:8443"
	getCtx := makeCtx("127.0.0.1:8080", "")
	getCtx.Request.Method = http.MethodGet
	getCtx.Request.RemoteAddr = "127.0.0.1:12345"
	getCtx.Request.Header.Set("X-Forwarded-Host", "docker.example.com:8443")
	getCtx.Request.Header.Set("X-Forwarded-Proto", "https")
	rpid, origin, ok = extractValidatedRPIDAndOrigin(getCtx)
	if !ok || rpid != "docker.example.com" || origin != "https://docker.example.com:8443" {
		t.Fatalf("expected X-Forwarded-Host RPID/Origin with port whitelist, got (%q, %q, ok=%v)", rpid, origin, ok)
	}
	if !isAllowedDomain("docker.example.com") {
		t.Fatalf("expected isAllowedDomain(rpid) to accept host from host:port whitelist")
	}
	if _, _, ok := extractValidatedRPIDAndOrigin(makeCtx("127.0.0.1:8080", "https://docker.example.com:9443")); ok {
		t.Fatalf("expected mismatched port origin rejected by host:port whitelist")
	}

	// 5. 未受信任来源 IP 不得伪造 X-Forwarded-Host / X-Forwarded-Proto
	conf.EnvCfg.TRUSTED_PROXIES = "127.0.0.1"
	conf.EnvCfg.TWOFA_ALLOWED_DOMAINS = ""
	untrustedCtx := makeCtx("watch.corp.com", "")
	untrustedCtx.Request.Method = http.MethodGet
	untrustedCtx.Request.RemoteAddr = "198.51.100.42:54321"
	untrustedCtx.Request.Header.Set("X-Forwarded-Host", "spoofed.example.com")
	untrustedCtx.Request.Header.Set("X-Forwarded-Proto", "https")
	rpid, origin, ok = extractValidatedRPIDAndOrigin(untrustedCtx)
	if !ok || rpid != "watch.corp.com" || origin != "http://watch.corp.com" {
		t.Fatalf("expected untrusted peer X-Forwarded-* ignored, got (%q, %q, ok=%v)", rpid, origin, ok)
	}

	// 6. 受信任代理 POST WebAuthn 且 TWOFA_ALLOWED_DOMAINS 为空时应优先采信 X-Forwarded-Host 匹配 Origin
	trustedPostCtx := makeCtx("127.0.0.1:8080", "https://docker.example.com:8443")
	trustedPostCtx.Request.RemoteAddr = "127.0.0.1:50000"
	trustedPostCtx.Request.Header.Set("X-Forwarded-Host", "docker.example.com:8443")
	trustedPostCtx.Request.Header.Set("X-Forwarded-Proto", "https")
	rpid, origin, ok = extractValidatedRPIDAndOrigin(trustedPostCtx)
	if !ok || rpid != "docker.example.com" || origin != "https://docker.example.com:8443" {
		t.Fatalf("expected trusted proxy POST Origin accepted via X-Forwarded-Host, got (%q, %q, ok=%v)", rpid, origin, ok)
	}

	// 7. 含端口的 TWOFA_ALLOWED_DOMAINS 不可因 Host 与 Origin hostname 相同而绕过端口限制（含空 Origin）
	conf.EnvCfg.TWOFA_ALLOWED_DOMAINS = "docker.example.com:8443"
	if _, _, ok := extractValidatedRPIDAndOrigin(makeCtx("docker.example.com:8443", "http://docker.example.com:3000")); ok {
		t.Fatalf("expected cross-port Origin on same hostname rejected by host:port whitelist")
	}
	if _, _, ok := extractValidatedRPIDAndOrigin(makeCtx("docker.example.com:9443", "https://docker.example.com:9443")); ok {
		t.Fatalf("expected disallowed port on same Host+Origin rejected by host:port whitelist")
	}
	if _, _, ok := extractValidatedRPIDAndOrigin(makeCtx("docker.example.com:9443", "")); ok {
		t.Fatalf("expected disallowed port with empty Origin rejected by host:port whitelist")
	}

	// 8. scheme://host:port 白名单同时通过 Origin 与 isAllowedDomain(rpid)
	conf.EnvCfg.TWOFA_ALLOWED_DOMAINS = "https://docker.example.com:8443"
	rpid, origin, ok = extractValidatedRPIDAndOrigin(makeCtx("127.0.0.1:8080", "https://docker.example.com:8443"))
	if !ok || rpid != "docker.example.com" || origin != "https://docker.example.com:8443" {
		t.Fatalf("expected scheme://host:port whitelist accepted, got (%q, %q, ok=%v)", rpid, origin, ok)
	}
	if !isAllowedDomain("docker.example.com") {
		t.Fatalf("expected isAllowedDomain(rpid) to extract hostname from scheme://host:port")
	}

	// 9. TWOFA_ALLOWED_DOMAINS 为空且请求 Host 缺失 hostname 时 fail-closed 拒绝任意 Origin
	conf.EnvCfg.TWOFA_ALLOWED_DOMAINS = ""
	if _, _, ok := extractValidatedRPIDAndOrigin(makeCtx(":8080", "https://evil.example.com")); ok {
		t.Fatalf("expected empty hostname in Host (:8080) with Origin rejected")
	}
	if _, _, ok := extractValidatedRPIDAndOrigin(makeCtx("", "https://evil.example.com")); ok {
		t.Fatalf("expected empty Host with Origin rejected")
	}

	// 10. NewRouterWithLifecycle 使用 ParseTrustedProxies 防止 [::1] 或单个非法项破坏 c.ClientIP()
	conf.EnvCfg.TRUSTED_PROXIES = "[::1],invalid-entry,127.0.0.1"
	routerEngine, cleanupFn := NewRouterWithLifecycle(zap.NewNop(), &dockercli.Client{}, nil, nil, nil, nil)
	defer cleanupFn()
	var seenClientIP string
	routerEngine.GET("/test-client-ip", func(c *gin.Context) {
		seenClientIP = c.ClientIP()
		c.Status(http.StatusOK)
	})
	ipReq := httptest.NewRequest(http.MethodGet, "/test-client-ip", nil)
	ipReq.RemoteAddr = "127.0.0.1:50000"
	ipReq.Header.Set("X-Forwarded-For", "203.0.113.9")
	routerEngine.ServeHTTP(httptest.NewRecorder(), ipReq)
	if seenClientIP != "203.0.113.9" {
		t.Fatalf("expected Gin c.ClientIP() == 203.0.113.9 despite [::1]/invalid entry, got %q", seenClientIP)
	}
}

func TestSetupTwoFATestServerRestoresOriginalEnvCfg(t *testing.T) {
	original := conf.EnvCfg
	snapshot := *original

	t.Run("isolated-subtest", func(t *testing.T) {
		setupTwoFATestServer(t)
		if conf.EnvCfg == original {
			t.Fatalf("expected setupTwoFATestServer to install a copied EnvConfig pointer")
		}
		if conf.EnvCfg.USER_NAME != "tester" || !conf.EnvCfg.IS_SECONDARY_VERIFICATION {
			t.Fatalf("expected subtest EnvConfig overrides applied, got %+v", *conf.EnvCfg)
		}
	})

	if conf.EnvCfg != original {
		t.Fatalf("expected conf.EnvCfg pointer restored after subtest cleanup: got %p, want %p", conf.EnvCfg, original)
	}
	if *conf.EnvCfg != snapshot {
		t.Fatalf("expected *conf.EnvCfg snapshot restored after subtest cleanup: got %+v, want %+v", *conf.EnvCfg, snapshot)
	}
}

func TestTwoFAUppercaseUsernameSurvivesRestartAndOTPReplayProtected(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()

	origEnv := conf.EnvCfg
	testEnv := *origEnv
	conf.EnvCfg = &testEnv
	t.Cleanup(func() { conf.EnvCfg = origEnv })
	origCfg := config.Get()
	t.Cleanup(func() {
		if origCfg != nil {
			config.SetGlobal(origCfg)
		}
	})
	t.Setenv("JWT_SECRET", "0123456789abcdef0123456789abcdef")

	cfgFile := filepath.Join(dir, "config.yaml")
	conf.EnvCfg.CONFIG_PATH = dir
	conf.EnvCfg.CONFIG_FILE = "config.yaml"
	conf.EnvCfg.USER_NAME = "AdminUser"
	conf.EnvCfg.USER_PASSWORD = "secret-password"
	conf.EnvCfg.IS_SECONDARY_VERIFICATION = true

	if _, err := config.Load(cfgFile); err != nil {
		t.Fatalf("load config: %v", err)
	}

	s := &Server{logger: zap.NewNop()}
	r := gin.New()
	g := r.Group("/api/v1/2fa")
	g.Use(auth.TempTokenMiddleware())
	{
		g.POST("/setup/otp/init", s.handleOTPSetupInit())
		g.POST("/setup/otp/verify", s.handleOTPSetupVerify())
		g.POST("/verify/otp", s.handleVerifyOTP())
	}

	tempTok1, err := auth.GenerateTempToken("AdminUser")
	if err != nil {
		t.Fatalf("generate temp token: %v", err)
	}
	initRec := doTwoFARequest(r, http.MethodPost, "/api/v1/2fa/setup/otp/init", tempTok1, nil)
	var initBody struct {
		Code int `json:"code"`
		Data struct {
			Secret string `json:"secret"`
		} `json:"data"`
	}
	if err := json.Unmarshal(initRec.Body.Bytes(), &initBody); err != nil || initBody.Code != 0 || initBody.Data.Secret == "" {
		t.Fatalf("otp init failed: %s", initRec.Body.String())
	}

	// 验证错误验证码不会覆盖并发新 init 的 secret
	initRec2 := doTwoFARequest(r, http.MethodPost, "/api/v1/2fa/setup/otp/init", tempTok1, nil)
	var initBody2 struct {
		Code int `json:"code"`
		Data struct {
			Secret string `json:"secret"`
		} `json:"data"`
	}
	if err := json.Unmarshal(initRec2.Body.Bytes(), &initBody2); err != nil || initBody2.Code != 0 || initBody2.Data.Secret == "" {
		t.Fatalf("second otp init failed: %s", initRec2.Body.String())
	}
	// 用旧 secret 失败后不应覆盖新 secret
	staleVerify := doTwoFARequest(r, http.MethodPost, "/api/v1/2fa/setup/otp/verify", tempTok1, map[string]string{
		"secret": initBody.Data.Secret,
		"code":   "000000",
	})
	var staleRes BaseRes
	_ = json.Unmarshal(staleVerify.Body.Bytes(), &staleRes)
	if staleRes.Code != CodeBadRequest {
		t.Fatalf("expected stale secret rejected, got %+v", staleRes)
	}

	// 用最新 secret 正常绑定
	code, err := totp.GenerateCode(initBody2.Data.Secret, time.Now().UTC())
	if err != nil {
		t.Fatalf("generate totp code: %v", err)
	}
	okVerify := doTwoFARequest(r, http.MethodPost, "/api/v1/2fa/setup/otp/verify", tempTok1, map[string]string{
		"secret": initBody2.Data.Secret,
		"code":   code,
	})
	var okRes BaseRes
	if err := json.Unmarshal(okVerify.Body.Bytes(), &okRes); err != nil || okRes.Code != 0 {
		t.Fatalf("otp setup verify failed: %s", okVerify.Body.String())
	}

	// 模拟服务重启通过 Viper 重新加载 YAML（Viper 会小写化 map key）
	if _, err := config.Load(cfgFile); err != nil {
		t.Fatalf("reload config after restart: %v", err)
	}

	// 重启后新签发 tempToken 必须识别到 AdminUser 已绑定 2FA，禁止重绑
	tempTok2, err := auth.GenerateTempToken("AdminUser")
	if err != nil {
		t.Fatalf("generate temp token 2: %v", err)
	}
	rebindRec := doTwoFARequest(r, http.MethodPost, "/api/v1/2fa/setup/otp/init", tempTok2, nil)
	if rebindRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 blocking rebind for AdminUser after restart, got %d body=%s", rebindRec.Code, rebindRec.Body.String())
	}

	// 刚用于绑定的同时间步 TOTP 码不能在同一窗口被重放登录
	replayRec := doTwoFARequest(r, http.MethodPost, "/api/v1/2fa/verify/otp", tempTok2, map[string]string{
		"code": code,
	})
	var replayRes BaseRes
	_ = json.Unmarshal(replayRec.Body.Bytes(), &replayRes)
	if replayRes.Code == 0 {
		t.Fatalf("expected same-timestep TOTP replay to be rejected, got success: %s", replayRec.Body.String())
	}
}
