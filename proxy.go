package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 代理探测：本机/局域网代理的连通性、协议、出口 IP
//
// 只做「探测」，不改全局网络：主程序的直连 IP 检测始终直连，
// 历史记录也只记直连 IP，代理出口 IP 只在界面上单独显示，绝不写进 history.json。

// 本机常见代理端口：Clash / Clash Verge / v2rayN / Shadowsocks / Privoxy ...
var commonProxyPorts = []int{7890, 7891, 7897, 7899, 1080, 1081, 10808, 10809, 8889, 8080, 8118, 20170, 20171}

// ProxyState 一次代理探测的结果
type ProxyState struct {
	Addr      string // host:port
	Type      string // http / socks5 / ""（没认出来）
	OK        bool   // 能连通且能通过它访问公网
	Latency   int    // TCP 握手毫秒
	ExitIP    string // 经代理看到的公网 IP
	ExitGeo   Geo
	DirectIP  string // 同一时刻直连看到的 IP
	Same      bool   // 出口 IP 和直连 IP 一样
	CheckedAt int64
	Err       string // 失败原因（已本地化的短句）
}

// ---------------------------------------------------------------- 配置读取

func proxyConfigured() bool {
	_, port, _, _, _ := proxySpec()
	return port > 0
}

// proxySpec 配置里的代理地址，host 缺省 127.0.0.1
func proxySpec() (host string, port int, typ, user, pass string) {
	storeMu.Lock()
	defer storeMu.Unlock()
	if store == nil {
		return "127.0.0.1", 0, "", "", ""
	}
	h := strings.TrimSpace(store.ProxyHost)
	if h == "" {
		h = "127.0.0.1"
	}
	return h, store.ProxyPort, store.ProxyType, store.ProxyUser, store.ProxyPass
}

func setProxySpec(host string, port int, typ, user, pass string) {
	storeMu.Lock()
	store.ProxyHost = host
	store.ProxyPort = port
	store.ProxyType = typ
	store.ProxyUser = user
	store.ProxyPass = pass
	store.cfgDirty = true
	saveStore(store)
	storeMu.Unlock()
}

// proxyHidden 主界面是否不显示代理状态（也不自动探测）
func proxyHidden() bool {
	storeMu.Lock()
	defer storeMu.Unlock()
	return store != nil && store.ProxyHide
}

func setProxyHidden(v bool) {
	storeMu.Lock()
	if store != nil && store.ProxyHide != v {
		store.ProxyHide = v
		store.cfgDirty = true
		saveStore(store)
	}
	storeMu.Unlock()
}

// normalizeProxyType 把用户在界面上选的类型收敛成 "auto" / "http" / "socks5"
func normalizeProxyType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "http", "https":
		return "http"
	case "socks5", "socks":
		return "socks5"
	}
	return "auto"
}

// parseProxySpec 解析用户输入：
//
//	7890                          → 127.0.0.1:7890
//	127.0.0.1:7890                → 同上
//	socks5://127.0.0.1:1080       → 带协议
//	user:pass@127.0.0.1:7890      → 带代理认证
func parseProxySpec(spec string) (host string, port int, typ, user, pass string, err error) {
	s := strings.TrimSpace(spec)
	if s == "" {
		return "", 0, "", "", "", errors.New("empty")
	}
	if i := strings.Index(s, "://"); i >= 0 {
		scheme := strings.ToLower(s[:i])
		s = s[i+3:]
		switch {
		case strings.HasPrefix(scheme, "socks5"), strings.HasPrefix(scheme, "socks"):
			typ = "socks5"
		case strings.HasPrefix(scheme, "http"):
			typ = "http"
		}
	}
	s = strings.TrimSuffix(strings.TrimSuffix(s, "/"), " ")
	if j := strings.Index(s, "/"); j >= 0 { // 去掉多余的路径
		s = s[:j]
	}
	if i := strings.LastIndex(s, "@"); i >= 0 { // 去掉 user:pass@
		cred := s[:i]
		s = s[i+1:]
		if j := strings.Index(cred, ":"); j >= 0 {
			user, pass = cred[:j], cred[j+1:]
		} else {
			user = cred
		}
	}
	host, pstr := "127.0.0.1", s
	if i := strings.LastIndex(s, ":"); i >= 0 {
		host, pstr = s[:i], s[i+1:]
	}
	host = strings.TrimSpace(host)
	if host == "" {
		host = "127.0.0.1"
	}
	p, e := strconv.Atoi(strings.TrimSpace(pstr))
	if e != nil || p <= 0 || p > 65535 {
		return "", 0, "", "", "", errors.New("bad port")
	}
	return host, p, typ, user, pass, nil
}

func proxyAddr(host string, port int) string {
	return net.JoinHostPort(host, strconv.Itoa(port))
}

// ---------------------------------------------------------------- 代理客户端

func httpProxyClient(host string, port int, user, pass string, timeout time.Duration) *http.Client {
	u := &url.URL{Scheme: "http", Host: proxyAddr(host, port)}
	if user != "" || pass != "" {
		u.User = url.UserPassword(user, pass) // 走 Proxy-Authorization: Basic
	}
	tr := &http.Transport{
		Proxy:                 http.ProxyURL(u),
		DialContext:           (&net.Dialer{Timeout: timeout}).DialContext,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
	}
	return &http.Client{Timeout: timeout, Transport: tr}
}

// socks5Client 走 SOCKS5 的 http 客户端（自己实现握手，不引第三方库）
func socks5Client(host string, port int, user, pass string, timeout time.Duration) *http.Client {
	dial := socks5Dialer(host, port, user, pass, timeout)
	tr := &http.Transport{
		DialContext:           dial,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
	}
	return &http.Client{Timeout: timeout, Transport: tr}
}

// socks5Dialer 返回一个 DialContext：连到代理、按 SOCKS5 协议打洞（可选用户名密码认证）
func socks5Dialer(host string, port int, user, pass string, timeout time.Duration) func(ctx context.Context, network, addr string) (net.Conn, error) {
	paddr := proxyAddr(host, port)
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		d := net.Dialer{Timeout: timeout}
		c, err := d.DialContext(ctx, "tcp", paddr)
		if err != nil {
			return nil, err
		}
		if err := socks5Handshake(c, addr, user, pass, timeout); err != nil {
			c.Close()
			return nil, err
		}
		return c, nil
	}
}

// socks5Handshake 在已连通的连接上完成 SOCKS5 握手 + CONNECT
//
// 不带账号密码时只报「无认证」；带了就同时报「无认证 / 用户名密码」，
// 服务器选了用户名密码再按 RFC 1929 送一次（Clash / v2ray 这类本地代理大多两种都收）。
func socks5Handshake(c net.Conn, target, user, pass string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	_ = c.SetDeadline(deadline)

	methods := []byte{0x00}
	if user != "" || pass != "" {
		methods = []byte{0x00, 0x02}
	}
	if _, err := c.Write(append([]byte{0x05, byte(len(methods))}, methods...)); err != nil {
		return err
	}
	buf := make([]byte, 2)
	if _, err := io.ReadFull(c, buf); err != nil {
		return err
	}
	if buf[0] != 0x05 {
		return fmt.Errorf("socks5: bad version %d", buf[0])
	}
	switch buf[1] {
	case 0x00: // 不需要认证
	case 0x02: // 用户名密码
		if user == "" && pass == "" {
			return fmt.Errorf("socks5: proxy requires username/password")
		}
		if len(user) > 255 || len(pass) > 255 {
			return fmt.Errorf("socks5: username/password too long")
		}
		auth := []byte{0x01, byte(len(user))}
		auth = append(auth, user...)
		auth = append(auth, byte(len(pass)))
		auth = append(auth, pass...)
		if _, err := c.Write(auth); err != nil {
			return err
		}
		if _, err := io.ReadFull(c, buf); err != nil {
			return err
		}
		if buf[1] != 0x00 {
			return fmt.Errorf("socks5: authentication failed (%d)", buf[1])
		}
	case 0xff:
		return fmt.Errorf("socks5: no acceptable auth method")
	default:
		return fmt.Errorf("socks5: auth method %#x not supported", buf[1])
	}

	h, pstr, err := net.SplitHostPort(target)
	if err != nil {
		return err
	}
	p, err := strconv.Atoi(pstr)
	if err != nil {
		return err
	}

	req := []byte{0x05, 0x01, 0x00} // CONNECT, RSV
	if ip := net.ParseIP(h); ip != nil && ip.To4() != nil {
		req = append(req, 0x01)
		req = append(req, ip.To4()...)
	} else {
		if len(h) > 255 {
			return errors.New("socks5: host too long")
		}
		req = append(req, 0x03, byte(len(h)))
		req = append(req, h...)
	}
	req = append(req, byte(p>>8), byte(p&0xff))
	if _, err := c.Write(req); err != nil {
		return err
	}

	if _, err := io.ReadFull(c, buf); err != nil { // VER, REP
		return err
	}
	if buf[0] != 0x05 {
		return fmt.Errorf("socks5: bad reply version %d", buf[0])
	}
	if buf[1] != 0x00 {
		return fmt.Errorf("socks5: request rejected (%d)", buf[1])
	}
	if _, err := io.ReadFull(c, buf[:1]); err != nil { // RSV
		return err
	}
	atyp := make([]byte, 1)
	if _, err := io.ReadFull(c, atyp); err != nil {
		return err
	}
	var skip int
	switch atyp[0] {
	case 0x01:
		skip = 4
	case 0x03:
		l := make([]byte, 1)
		if _, err := io.ReadFull(c, l); err != nil {
			return err
		}
		skip = int(l[0])
	case 0x04:
		skip = 16
	default:
		return fmt.Errorf("socks5: bad address type %d", atyp[0])
	}
	if _, err := io.ReadFull(c, make([]byte, skip+2)); err != nil { // 地址 + 端口
		return err
	}
	_ = c.SetDeadline(time.Time{}) // 握手完成，交还给上层控制超时
	return nil
}

// ---------------------------------------------------------------- 协议识别

// detectProxyType 连上去猜协议：先试 SOCKS5 握手，再试 HTTP CONNECT
func detectProxyType(host string, port int) string {
	if probeSocks5(host, port) {
		return "socks5"
	}
	if probeHTTPConnect(host, port) {
		return "http"
	}
	return ""
}

func probeSocks5(host string, port int) bool {
	c, err := net.DialTimeout("tcp", proxyAddr(host, port), 1200*time.Millisecond)
	if err != nil {
		return false
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(1200 * time.Millisecond))
	if _, err := c.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		return false
	}
	buf := make([]byte, 2)
	if _, err := io.ReadFull(c, buf); err != nil {
		return false
	}
	return buf[0] == 0x05
}

func probeHTTPConnect(host string, port int) bool {
	c, err := net.DialTimeout("tcp", proxyAddr(host, port), 1200*time.Millisecond)
	if err != nil {
		return false
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(1200 * time.Millisecond))
	req := "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n"
	if _, err := c.Write([]byte(req)); err != nil {
		return false
	}
	buf := make([]byte, 32)
	n, err := c.Read(buf)
	if err != nil || n < 12 {
		return false
	}
	s := string(buf[:n])
	return strings.HasPrefix(s, "HTTP/1.") && strings.Contains(s, " 2")
}

// ---------------------------------------------------------------- 探测主流程

// errReason 把网络错误归成几个短原因，界面按语言翻译
func errReason(err error) string {
	if err == nil {
		return ""
	}
	low := strings.ToLower(err.Error())
	switch {
	case strings.Contains(low, "refused"), strings.Contains(low, "actively refused"):
		return "refused"
	case strings.Contains(low, "timeout"), strings.Contains(low, "timed out"), strings.Contains(low, "deadline"):
		return "timeout"
	case strings.Contains(low, "no such host"), strings.Contains(low, "not known"):
		return "dns"
	case strings.Contains(low, "auth"), strings.Contains(low, "rejected"), strings.Contains(low, "credentials"):
		return "auth"
	}
	return "other"
}

func proxyErrText(err error) string {
	reason := errReason(err)
	if reason == "other" {
		s := err.Error()
		if len(s) > 90 {
			s = s[:90]
		}
		return s
	}
	return T("proxy.err_" + reason)
}

// probeProxy 探测一个代理：
//
//  1. TCP 能不能连上（顺带量握手耗时）
//  2. 是 HTTP 还是 SOCKS5（类型选了「自动」才现场识别）
//  3. 通过它查一次公网 IP，得到「出口 IP」
//  4. 和直连 IP 比一下，判断代理到底有没有生效
//
// 探测成功且出口和直连不同时，顺带把出口 IP 记进「代理」这一类记录（见 recordProxySession）。
func probeProxy(host string, port int, typ, user, pass, directIP string) ProxyState {
	st := ProxyState{Addr: proxyAddr(host, port), DirectIP: directIP, CheckedAt: time.Now().Unix()}

	if fake := os.Getenv("IPWATCH_FAKE_PROXY_IP"); fake != "" && net.ParseIP(fake) != nil {
		// 截图用：直接给一个假结果
		st.Type = "http"
		if typ != "" && typ != "auto" {
			st.Type = typ
		}
		st.OK, st.ExitIP, st.Latency = true, fake, 8
		// 截图用的出口归属地：优先 IPWATCH_FAKE_PROXY_GEO，没设就沿用 IPWATCH_FAKE_GEO
		if g, ok := fakeGeo(os.Getenv("IPWATCH_FAKE_PROXY_GEO")); ok {
			st.ExitGeo = g
		} else if g, ok := fetchGeo(fake); ok {
			st.ExitGeo = g
		}
		st.Same = directIP != "" && fake == directIP
		if !st.Same {
			recordProxySession(st.ExitIP)
		}
		return st
	}

	start := time.Now()
	c, err := net.DialTimeout("tcp", st.Addr, 1500*time.Millisecond)
	if err != nil {
		st.Err = proxyErrText(err)
		return st
	}
	c.Close()
	st.Latency = int(time.Since(start).Milliseconds())

	kind := normalizeProxyType(typ)
	if kind == "auto" {
		kind = detectProxyType(host, port)
	}
	st.Type = kind
	if kind == "" {
		st.Err = T("proxy.err_proto")
		return st
	}

	var cl *http.Client
	if kind == "socks5" {
		cl = socks5Client(host, port, user, pass, 6*time.Second)
	} else {
		cl = httpProxyClient(host, port, user, pass, 6*time.Second)
	}

	// 只用境外回显源：代理客户端的分流规则会把国内源直连，混进来就探不出真出口
	d := detectIPv4With(cl, proxySources, 2, false)
	if d.ip == "" {
		st.Err = T("proxy.err_noexit")
		return st
	}
	st.ExitIP = d.ip
	st.OK = true
	st.Same = directIP != "" && d.ip == directIP
	g, ok := fetchGeo(d.ip)
	if !ok { // 直连查不到归属地时，借代理再查一次
		g, ok = fetchGeoWith(cl, d.ip)
	}
	if ok {
		st.ExitGeo = g
	}
	// 出口和直连不同的才有意义：记进「最近记录」，类型显示为代理
	if !st.Same {
		recordProxySession(st.ExitIP)
	}
	return st
}

// scanLocalProxies 扫本机常见端口，返回能连上的那些（带协议）
func scanLocalProxies() []ProxyState {
	var (
		mu   sync.Mutex
		out  []ProxyState
		wg   sync.WaitGroup
		seen = map[int]bool{}
	)
	for _, p := range commonProxyPorts {
		if seen[p] {
			continue
		}
		seen[p] = true
		wg.Add(1)
		go func(p int) {
			defer wg.Done()
			addr := proxyAddr("127.0.0.1", p)
			start := time.Now()
			c, err := net.DialTimeout("tcp", addr, 250*time.Millisecond)
			if err != nil {
				return
			}
			c.Close()
			kind := detectProxyType("127.0.0.1", p)
			if kind == "" {
				return
			}
			mu.Lock()
			out = append(out, ProxyState{
				Addr: addr, Type: kind, OK: true,
				Latency: int(time.Since(start).Milliseconds()), CheckedAt: time.Now().Unix(),
			})
			mu.Unlock()
		}(p)
	}
	wg.Wait()
	// 按端口号排序，输出稳定
	sort.Slice(out, func(i, j int) bool { return proxyPort(out[i].Addr) < proxyPort(out[j].Addr) })
	return out
}

func proxyPort(addr string) int {
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		if p, err := strconv.Atoi(addr[i+1:]); err == nil {
			return p
		}
	}
	return 0
}

// ---------------------------------------------------------------- 显示文案

// proxyBadgeLines 底部按钮区右侧那块代理状态，固定两行：
//
//	第一行：代理 地址 协议 · 已生效 / 出口=直连 / 检测中… / 不可用
//	第二行：出口 IP · 归属地（和面板里「直连 → 出口 · 归属地」同一个数据来源）
//
// 返回的 kind 决定整块用什么颜色："off" 未配置 / "ok" 生效 / "warn" 出口同直连 / "err" 不可用 / "busy" 检测中
func proxyBadgeLines(st *ProxyState, busy bool) (line1, line2, kind string) {
	addr := ""
	if st != nil {
		addr = st.Addr
	}
	if addr == "" {
		h, p, _, _, _ := proxySpec()
		if p > 0 {
			addr = proxyAddr(h, p)
		}
	}
	if addr == "" {
		return T("proxy.badge_off"), "", "off"
	}
	if busy || st == nil {
		return Tf("proxy.badge_busy", addr), "", "busy"
	}
	if !st.OK {
		return Tf("proxy.badge_fail", st.Addr), "", "err"
	}

	head := Tf("proxy.badge_ok", st.Addr, strings.ToUpper(st.Type))
	tail, kind := T("proxy.badge_diff"), "ok"
	if st.Same {
		tail, kind = T("proxy.badge_same"), "warn"
	}
	line2 = st.ExitIP
	if g := geoText(st.ExitGeo); g != "—" {
		line2 += " · " + g
	}
	return head + " · " + tail, line2, kind
}

// geoShort 出口 IP 的短归属地（国家 + 城市），给按钮区那块窄地方用
func geoShort(g Geo) string {
	country := strings.TrimSpace(g.Country)
	region := strings.TrimSpace(g.Region)
	city := strings.TrimSpace(g.City)
	if city == "" {
		city = region
	}
	switch {
	case city != "" && city == country:
		city = ""
	case city != "" && strings.Contains(country, city):
		city = ""
	}
	switch {
	case country != "" && city != "":
		return country + " " + city
	case country != "":
		return country
	}
	return city
}

// proxySummary 一行紧凑描述（CLI 用）
func proxySummary(st ProxyState) string {
	if st.Addr == "" {
		return "—"
	}
	if !st.OK {
		return fmt.Sprintf("%s · %s", st.Addr, st.Err)
	}
	tail := T("proxy.same")
	if !st.Same {
		tail = T("proxy.diff")
	}
	return fmt.Sprintf("%s · %s · %s %s · %s", st.Addr, strings.ToUpper(st.Type), T("proxy.exit"), st.ExitIP, tail)
}

// clipRunes 截断长文案（错误信息可能很长）
func clipRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
