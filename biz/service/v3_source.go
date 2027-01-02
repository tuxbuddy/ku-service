package service

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

type v3Connection struct {
	Origin    string `json:"origin"`
	Username  string `json:"username"`
	Password  string `json:"password,omitempty"`
	Passcode  string `json:"passcode,omitempty"`
	AccessKey string `json:"accessKey,omitempty"`
	SkipTLS   bool   `json:"skipTLS,omitempty"`
}

// Bind the migration client to one origin and a single resolved address.
// An operator can opt in to specific local/dev origins. The user cannot
// provide arbitrary paths, outbound headers, proxies or redirect targets.
func v3NewClient(ctx context.Context, conn *v3Connection) (*http.Client, error) {
	u, err := url.Parse(strings.TrimSpace(conn.Origin))
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("请填写 v3 站点根地址，不要包含路径、账号或查询参数")
	}
	conn.Origin = u.Scheme + "://" + u.Host
	allowed := false
	list := strings.TrimSpace(os.Getenv("KUBUDDY_V3_ORIGINS"))
	for item := range strings.SplitSeq(list, ",") {
		if strings.EqualFold(strings.TrimRight(strings.TrimSpace(item), "/"), conn.Origin) {
			allowed = true
			break
		}
	}
	if list != "" && !allowed {
		return nil, errors.New("该来源不在服务端配置的 KUBUDDY_V3_ORIGINS 列表中")
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", u.Hostname())
	if err != nil || len(ips) == 0 {
		return nil, errors.New("无法解析 v3 站点")
	}
	port := u.Port()
	if port == "" {
		port = "443"
		if u.Scheme == "http" {
			port = "80"
		}
	}
	var target netip.Addr
	for _, ip := range ips {
		addr := ip.Unmap()
		if addr.Zone() != "" || addr.IsLinkLocalUnicast() || addr.IsUnspecified() || addr.IsMulticast() || (!addr.IsGlobalUnicast() && (!allowed || !addr.IsLoopback())) {
			continue
		}
		if !allowed && (u.Scheme != "https" || conn.SkipTLS || addr.IsPrivate()) {
			continue
		}
		target = addr
		break
	}
	if !target.IsValid() {
		return nil, errors.New("内网、自签名或 HTTP 来源需先将站点根地址加入 KUBUDDY_V3_ORIGINS。禁止访问链路本地地址")
	}
	dial := net.Dialer{Timeout: 6 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dial.DialContext(ctx, network, net.JoinHostPort(target.String(), port))
		},
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: conn.SkipTLS && allowed}, // explicitly pinned operator-approved v3 origin
		ResponseHeaderTimeout: 15 * time.Second, MaxResponseHeaderBytes: 64 << 10, MaxIdleConnsPerHost: 4,
	}
	jar, _ := cookiejar.New(nil)
	return &http.Client{Transport: transport, Timeout: 30 * time.Second, Jar: jar, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 7 || !strings.EqualFold(r.URL.Host, u.Host) || r.URL.Scheme != u.Scheme || r.URL.User != nil || r.Method != http.MethodGet {
			return errors.New("v3 登录跳转必须在本站")
		}
		return nil
	}}, nil
}

func v3Read(ctx context.Context, client *http.Client, conn *v3Connection, path, ct string, body []byte) ([]byte, error) {
	method := http.MethodGet
	if ct != "" {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, conn.Origin+path, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("v3 请求参数错误")
	}
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("无法访问 v3，请检查网络、TLS 证书和站点的对外地址配置")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		switch res.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return nil, errors.New("v3 拒绝访问，请检查登录凭据、验证码和管理权限")
		case http.StatusFailedDependency:
			return nil, errors.New("v3 依赖服务未就绪，请检查源站的审计数据库等组件")
		}
		return nil, fmt.Errorf("v3 返回 HTTP %d", res.StatusCode)
	}
	const limit = 8 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(data) > limit {
		return nil, errors.New("v3 返回的数据不完整或超过 8 MiB")
	}
	return data, nil
}

var v3LoginAction = regexp.MustCompile(`requestForm\.action\s*=\s*("[^"\r\n]+")`)
var v3OTP = regexp.MustCompile(`^[0-9]{6}$`)

func v3SignIn(ctx context.Context, client *http.Client, conn *v3Connection) error {
	site, _ := url.Parse(conn.Origin)
	if conn.Username == "" || len(conn.Username) > 160 {
		return errors.New("需要 v3 用户名")
	}
	if conn.AccessKey != "" {
		if conn.Password != "" || strings.Count(conn.AccessKey, ".") != 1 {
			return errors.New("请选择一种认证方式，访问密钥格式为 AK.SK")
		}
		cookies := []*http.Cookie{{Name: "KuboardUsername", Value: conn.Username, Path: "/"}, {Name: "KuboardAccessKey", Value: conn.AccessKey, Path: "/"}}
		for _, cookie := range cookies {
			if cookie.Valid() != nil {
				return errors.New("访问密钥格式不合法")
			}
		}
		client.Jar.SetCookies(site, cookies)
		return nil
	}
	if conn.Password == "" || len(conn.Password) > 1024 {
		return errors.New("需要 v3 密码")
	}
	if conn.Passcode != "" && !v3OTP.MatchString(conn.Passcode) {
		return errors.New("请输入 6 位动态验证码")
	}
	form, err := v3Read(ctx, client, conn, "/login", "", nil)
	if err != nil {
		return err
	}
	match := v3LoginAction.FindSubmatch(form)
	var path string
	if len(match) != 2 || json.Unmarshal(match[1], &path) != nil {
		return errors.New("该站点没有内置登录表单，请使用 v3 访问密钥")
	}
	dest, err := site.Parse(html.UnescapeString(path))
	if err != nil || dest.User != nil || dest.Host != site.Host || dest.Scheme != site.Scheme || dest.Path != "/sso/auth/default" {
		return errors.New("无法确认 v3 自带登录入口，请使用访问密钥")
	}
	payload, _ := json.Marshal(map[string]string{"username": conn.Username, "password": conn.Password})
	response, err := v3Read(ctx, client, conn, "/login/password", "application/json", payload)
	if err != nil {
		return err
	}
	var precheck struct {
		Status string `json:"status"`
		MFA    string `json:"mfaStatus"`
	}
	if json.Unmarshal(response, &precheck) != nil || precheck.Status != "success" {
		return errors.New("v3 用户名或密码校验失败")
	}
	if precheck.MFA == "Configured" && conn.Passcode == "" {
		return errors.New("此账号已开启双因子认证，请填写 6 位验证码")
	}
	payload, _ = json.Marshal(map[string]string{"password": conn.Password, "passcode": conn.Passcode})
	values := url.Values{"login": {conn.Username}, "password": {string(payload)}}
	if _, err := v3Read(ctx, client, conn, dest.RequestURI(), "application/x-www-form-urlencoded", []byte(values.Encode())); err != nil {
		return err
	}
	for _, cookie := range client.Jar.Cookies(site) {
		if cookie.Name == "KuboardToken" && cookie.Value != "" {
			return nil
		}
	}
	return errors.New("v3 登录未完成，请核对验证码或改用访问密钥")
}

// Decode into an allow-list. Never return source cookies, MFA enrollment,
// private keys, tokens, password hashes or the original cluster specs.
type v3Object struct {
	Kind     string `json:"kind"`
	Metadata struct {
		Name    string `json:"name"`
		Cluster string `json:"cluster,omitempty"`
	} `json:"metadata"`
	Spec struct {
		FullName       string          `json:"fullName,omitempty"`
		Email          string          `json:"email,omitempty"`
		Description    string          `json:"description,omitempty"`
		User           string          `json:"user,omitempty"`
		Group          string          `json:"group,omitempty"`
		Subject        *v3Ref          `json:"subject,omitempty"`
		Role           *v3Ref          `json:"role,omitempty"`
		Resources      map[string]bool `json:"resources,omitempty"`
		ConnectionType string          `json:"connectionType,omitempty"`
		APIServer      string          `json:"apiServer,omitempty"`
		APIServerURL   string          `json:"apiServerUrl,omitempty"`
	} `json:"spec"`
	Status struct {
		Enabled *bool `json:"enabled,omitempty"`
	} `json:"status"`
}
type v3Ref struct {
	Kind string `json:"kind,omitempty"`
	Name string `json:"name"`
}
type v3Dataset struct {
	Items    []v3Object `json:"items"`
	Warnings []string   `json:"warnings"`
	Branding struct {
		Name       string `json:"name,omitempty"`
		LoginTitle string `json:"loginTitle,omitempty"`
		Footer     string `json:"footer,omitempty"`
	} `json:"branding"`
	Login struct {
		LoginType string `json:"loginType"`
		MFA       struct {
			ForceMFA     bool `json:"forceMfa"`
			ForceSession bool `json:"forceSession"`
		} `json:"mfaPolicy"`
	} `json:"login"`
}

func v3Load(ctx context.Context, conn *v3Connection) (*v3Dataset, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	client, err := v3NewClient(ctx, conn)
	if err != nil {
		return nil, err
	}
	defer client.CloseIdleConnections()
	if err := v3SignIn(ctx, client, conn); err != nil {
		return nil, err
	}
	result := &v3Dataset{Items: []v3Object{}, Warnings: []string{}}
	read := func(path string, target any) error {
		data, err := v3Read(ctx, client, conn, path, "", nil)
		if err != nil {
			return err
		}
		if json.Unmarshal(data, target) != nil {
			return errors.New("v3 返回内容不符合预期，请检查来源版本与权限")
		}
		return nil
	}
	loadKind := func(cluster, kind string) error {
		path := "/kuboard-api/cluster/" + url.PathEscape(cluster) + "/kind/" + kind
		if kind == "KubernetesCluster" {
			path = "/kuboard-api/kind/KubernetesCluster"
		}
		var list struct {
			Kind  string     `json:"kind"`
			Items []v3Object `json:"items"`
		}
		if err := read(path, &list); err != nil {
			return err
		}
		if list.Kind == "" && list.Items == nil {
			return errors.New("未返回资源列表")
		}
		if len(list.Items)+len(result.Items) > 20000 {
			return errors.New("源数据超过 20000 项，请拆分离线导入")
		}
		for _, object := range list.Items {
			if object.Kind != kind || object.Metadata.Name == "" {
				continue
			}
			if kind == "KuboardAuthClusterRoleBinding" {
				object.Metadata.Cluster = cluster
			}
			if kind == "KubernetesCluster" {
				object.Spec.APIServer = v3SafeServer(object.Spec.APIServer)
				object.Spec.APIServerURL = v3SafeServer(object.Spec.APIServerURL)
			}
			result.Items = append(result.Items, object)
		}
		return nil
	}
	successes := 0
	var lastError error
	for _, kind := range []string{"KuboardAuthUser", "KuboardAuthGroup", "KuboardAuthUserInGroup", "KuboardAuthRole", "KuboardAuthGlobalRoleBinding", "KubernetesCluster"} {
		if err := loadKind("GLOBAL", kind); err != nil {
			lastError = err
			result.Warnings = append(result.Warnings, kind+" · "+err.Error())
		} else {
			successes++
		}
	}
	if successes == 0 {
		return nil, lastError
	}
	for _, o := range result.Items {
		if o.Kind != "KubernetesCluster" {
			continue
		}
		if !validV3Name(o.Metadata.Name) {
			result.Warnings = append(result.Warnings, "忽略不合法的集群名称")
			continue
		}
		if err := loadKind(o.Metadata.Name, "KuboardAuthClusterRoleBinding"); err != nil {
			result.Warnings = append(result.Warnings, o.Metadata.Name+" · "+err.Error())
		}
	}
	if err := read("/configured/brand", &result.Branding); err != nil {
		result.Warnings = append(result.Warnings, "未读取品牌配置")
	}
	if err := read("/configured/login-policy", &result.Login); err != nil {
		result.Warnings = append(result.Warnings, "未读取登录策略")
	}
	return result, nil
}

func v3SafeServer(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	return u.Scheme + "://" + u.Host
}
