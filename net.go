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

var ipv4Re = regexp.MustCompile(`\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}\b`)

var httpClient = &http.Client{Timeout: 6 * time.Second}

func fetchText(url string) (string, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "curl/8.4.0")
	req.Header.Set("Accept", "*/*")
	resp, err := httpClient.Do(req)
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
	// 截图/测试用：把检测结果替换成指定 IP，避免把自己的真实公网 IP 拍进截图。
	// 只在设置了环境变量时生效，正常使用完全无感。
	if fake := os.Getenv("IPWATCH_FAKE_IP"); fake != "" {
		if net.ParseIP(fake).To4() != nil {
			return detectResult{ip: fake, agree: len(sources), ok: len(sources)}
		}
	}
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		got  []string
		errs []string
	)
	for _, u := range sources {
		wg.Add(1)
		go func(u string) {
			defer wg.Done()
			txt, err := fetchText(u)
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
	if n >= 2 || len(counts) == 1 {
		return detectResult{ip: best, agree: n, ok: len(got), errs: errs}
	}
	return detectResult{agree: n, ok: len(got), errs: errs}
}

func fetchGeo(ip string) (Geo, bool) {
	// 截图/测试用：归属地也允许用 IPWATCH_FAKE_GEO="中国|北京市|北京市|中国移动" 指定
	if fake := os.Getenv("IPWATCH_FAKE_GEO"); fake != "" {
		f := strings.Split(fake, "|")
		for len(f) < 4 {
			f = append(f, "")
		}
		return Geo{f[0], f[1], f[2], f[3]}, true
	}
	url := fmt.Sprintf("http://ip-api.com/json/%s?lang=zh-CN&fields=status,country,regionName,city,isp", ip)
	txt, err := fetchText(url)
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
	low := strings.ToLower(isp)
	for _, kv := range ispAliases {
		if strings.Contains(low, kv[0]) {
			return kv[1]
		}
	}
	if len([]rune(isp)) > 16 {
		return string([]rune(isp)[:15]) + "…"
	}
	return isp
}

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
