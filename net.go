package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// 公网 IPv4 探测与归属地查询

// ---------------------------------------------------------------- 公网 IP 探测

var sources = []string{
	"https://ip.3322.net",
	"https://ipinfo.io/ip",
	"https://ipv4.icanhazip.com",
	"http://members.3322.org/dyndns/getip",
	"https://ddns.oray.com/checkip",
}

// proxySources 是「经代理访问」时用的回显源，全部在境外。
//
// 本地代理（Clash / v2rayN / sing-box）默认走分流规则，国内 IP 一律直连：
// 这时用国内的源（ip.3322.net / ddns.oray.com …）探出口，拿到的是直连 IP，
// 而且它们占多数，投票结果会把「代理已生效」判成「没走代理」。
// 所以走代理探测必须只用境外源，请求才会真正穿过隧道。
var proxySources = []string{
	"https://api.ipify.org",
	"https://ipv4.icanhazip.com",
	"https://ipinfo.io/ip",
	"https://ifconfig.me/ip",
	"https://checkip.amazonaws.com",
}

var ipv4Re = regexp.MustCompile(`\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}\b`)

var httpClient = &http.Client{Timeout: 6 * time.Second}

func fetchText(url string) (string, error) {
	return fetchTextWith(httpClient, url)
}

// fetchTextWith 用指定客户端取文本（代理探测时换成走代理的客户端）
func fetchTextWith(client *http.Client, url string) (string, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "curl/8.4.0")
	req.Header.Set("Accept", "*/*")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func pickIPv4(s string) string {
	for _, tok := range ipv4Re.FindAllString(s, -1) {
		ip := net.ParseIP(tok)
		if ip != nil && ip.To4() != nil {
			return ip.To4().String()
		}
	}
	return ""
}

type detectResult struct {
	ip    string
	agree int
	ok    int
	errs  []string
}

// detectIPv4 并发查多个源，至少两家一致才采信，避免单点抖动误判换 IP。
func detectIPv4() detectResult {
	return detectIPv4With(httpClient, sources, 2, true)
}

// detectIPv4With 可以指定客户端（代理探测时传入走代理的客户端）、源列表与采信门槛。
//
//	list      要查的回显源；走代理时必须用 proxySources
//	quorum    至少几家一致才采信
//	allowFake 是否响应 IPWATCH_FAKE_IP（只有直连检测才用，避免代理结果被假数据污染）
func detectIPv4With(client *http.Client, list []string, quorum int, allowFake bool) detectResult {
	// 截图/测试用：把检测结果替换成指定 IP，避免把自己的真实公网 IP 拍进截图。
	// 只在设置了环境变量时生效，正常使用完全无感。
	if allowFake {
		if fake := os.Getenv("IPWATCH_FAKE_IP"); fake != "" {
			if net.ParseIP(fake).To4() != nil {
				return detectResult{ip: fake, agree: len(list), ok: len(list)}
			}
		}
	}
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		got  []string
		errs []string
	)
	for _, u := range list {
		wg.Add(1)
		go func(u string) {
			defer wg.Done()
			txt, err := fetchTextWith(client, u)
			ip := ""
			if err == nil {
				ip = pickIPv4(txt)
			}
			mu.Lock()
			defer mu.Unlock()
			if ip != "" {
				got = append(got, ip)
			} else if err != nil {
				errs = append(errs, err.Error())
			}
		}(u)
	}
	wg.Wait()

	if len(got) == 0 {
		return detectResult{errs: errs}
	}
	counts := map[string]int{}
	for _, ip := range got {
		counts[ip]++
	}
	best, n := "", 0
	for ip, c := range counts {
		if c > n || (c == n && ip < best) {
			best, n = ip, c
		}
	}
	if n >= quorum || len(counts) == 1 {
		return detectResult{ip: best, agree: n, ok: len(got), errs: errs}
	}
	return detectResult{agree: n, ok: len(got), errs: errs}
}

// fakeGeo 解析截图用归属地："国|省|市|运营商"
func fakeGeo(s string) (Geo, bool) {
	if strings.TrimSpace(s) == "" {
		return Geo{}, false
	}
	f := strings.Split(s, "|")
	for len(f) < 4 {
		f = append(f, "")
	}
	return Geo{f[0], f[1], f[2], f[3]}, true
}

func fetchGeo(ip string) (Geo, bool) {
	return fetchGeoWith(httpClient, ip)
}

// fetchGeoWith 用指定客户端查归属地；走代理探测出口 IP 时优先直连查，
// 直连查不到再改走代理（ip-api 在个别网络下会拦直连）。
func fetchGeoWith(client *http.Client, ip string) (Geo, bool) {
	// 截图/测试用：归属地也允许用 IPWATCH_FAKE_GEO="中国|北京市|北京市|中国移动" 指定
	if g, ok := fakeGeo(os.Getenv("IPWATCH_FAKE_GEO")); ok {
		return g, true
	}
	// 归属地语言跟随界面语言（ip-api 支持 zh-CN / en / ja / ko），缓存按「IP|语言」分开存
	url := fmt.Sprintf("http://ip-api.com/json/%s?lang=%s&fields=status,country,regionName,city,isp", ip, geoAPILang())
	txt, err := fetchTextWith(client, url)
	if err != nil {
		return Geo{}, false
	}
	var raw struct {
		Status     string `json:"status"`
		Country    string `json:"country"`
		RegionName string `json:"regionName"`
		City       string `json:"city"`
		ISP        string `json:"isp"`
	}
	if json.Unmarshal([]byte(txt), &raw) != nil || raw.Status != "success" {
		return Geo{}, false
	}
	return Geo{raw.Country, raw.RegionName, raw.City, raw.ISP}, true
}

var ispAliases = [][2]string{
	{"china mobile", "中国移动"}, {"chinamobile", "中国移动"}, {"cmnet", "中国移动"},
	{"china unicom", "中国联通"}, {"chinauninet", "中国联通"},
	{"china telecom", "中国电信"}, {"chinatelecom", "中国电信"},
	{"china education", "教育网"}, {"cernet", "教育网"},
	{"alibaba", "阿里云"}, {"aliyun", "阿里云"}, {"tencent", "腾讯云"},
	{"huawei cloud", "华为云"}, {"ucloud", "UCloud"}, {"amazon", "AWS"},
	{"google", "Google"}, {"cloudflare", "Cloudflare"}, {"microsoft", "Azure"},
}

func shortISP(isp string) string {
	if curLang == langZH { // 只有中文界面才换成中文简称，其它语言保留源站给的写法
		low := strings.ToLower(isp)
		for _, kv := range ispAliases {
			if strings.Contains(low, kv[0]) {
				return kv[1]
			}
		}
	}
	// 卡面字体已经会自动缩小，这里只挡掉极端长的运营商名
	if len([]rune(isp)) > 28 {
		return string([]rune(isp)[:27]) + "…"
	}
	return isp
}

// geoAPILang 把界面语言翻成 ip-api 的 lang 参数
func geoAPILang() string {
	switch curLang {
	case langZH:
		return "zh-CN"
	case langJA:
		return "ja"
	case langKO:
		return "ko"
	}
	return "en"
}

// geoKey 归属地缓存键：同一个 IP 在不同语言下分开缓存，避免切换语言后显示旧语言的城市名
func geoKey(ip string) string { return ip + "|" + string(curLang) }

func geoText(g Geo) string {
	if g.Country == "" && g.Region == "" && g.City == "" && g.ISP == "" {
		return "—"
	}
	var parts []string
	for _, s := range []string{g.Country, g.Region, g.City} {
		if s == "" {
			continue
		}
		dup := false
		for _, p := range parts {
			if strings.Contains(p, s) {
				dup = true
			}
		}
		if !dup {
			parts = append(parts, s)
		}
	}
	place := strings.Join(parts, " ")
	if isp := shortISP(g.ISP); isp != "" {
		if place == "" {
			return isp
		}
		return place + " · " + isp
	}
	return place
}
