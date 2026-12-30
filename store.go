package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// 本地存档（JSON）· 使用记录与判定 · 各种格式化

// ---------------------------------------------------------------- 数据

const (
	defaultInterval = 15
	minInterval     = 3
	maxInterval     = 3600
	appName         = "IPWatch"
)

// 数据目录固定，与版本、运行目录无关：
//
//	IPWATCH_HOME 环境变量（可选，用于测试或便携部署）
//	否则 ~/.ipwatch           Windows: %USERPROFILE%\.ipwatch
//
// 目录内三个文件，各管一件事，升级换版本不会互相覆盖：
//
//	config.json   配置：检测间隔、关闭行为
//	history.json  历史记录：每个 IP 的使用段（丢了就真丢了，最要紧）
//	geo.json      缓存：归属地查询结果，删掉只会重新查一次
const schemaVersion = 1

var (
	dataDir    string
	cfgFile    string
	histFile   string
	geoFile    string
	legacyFile string
)

type Session struct {
	IP     string `json:"ip"`
	Start  int64  `json:"start"`
	End    int64  `json:"end"`
	Checks int    `json:"checks"`
}

type Geo struct {
	Country string `json:"country"`
	Region  string `json:"region"`
	City    string `json:"city"`
	ISP     string `json:"isp"`
}

// Config 是 config.json 的内容（配置，可手工改）
type Config struct {
	Schema   int `json:"schema"`
	Interval int `json:"interval"`
	// CloseAction 关闭按钮的行为："tray" 收进托盘 / "quit" 直接退出 / "" 还没选过（下次会问）
	CloseAction string `json:"closeAction,omitempty"`
	// Lang 界面语言：auto / zh / en / ja / ko
	Lang string `json:"lang,omitempty"`
	// Theme 主题：auto / dark / light
	Theme string `json:"theme,omitempty"`
	// Proxy 代理探测地址（只影响「代理检测」，不影响直连 IP 与历史记录）
	Proxy *ProxyCfg `json:"proxy,omitempty"`
}

// ProxyCfg 本地代理地址；host 缺省 127.0.0.1，type 缺省 auto（自动认 HTTP / SOCKS5）
type ProxyCfg struct {
	Host string `json:"host,omitempty"`
	Port int    `json:"port,omitempty"`
	Type string `json:"type,omitempty"`
}

// History 是 history.json 的内容（历史记录，务必保留）
type History struct {
	Schema   int       `json:"schema"`
	Updated  int64     `json:"updated"`
	Sessions []Session `json:"sessions"`
}

// GeoCache 是 geo.json 的内容（缓存，可随时删）
type GeoCache struct {
	Schema int            `json:"schema"`
	Geo    map[string]Geo `json:"geo"`
}

type Store struct {
	Sessions    []Session
	Interval    int
	Geo         map[string]Geo
	Updated     int64
	CloseAction string
	Lang        string
	Theme       string

	// 代理探测：只用于「代理检测」面板，直连检测与历史记录不受影响
	ProxyHost string
	ProxyPort int
	ProxyType string

	cfgDirty bool
	geoDirty bool
}

var (
	storeMu sync.Mutex
	store   *Store
)

func initPaths() {
	dir := os.Getenv("IPWATCH_HOME")
	if dir == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			dir = filepath.Join(home, ".ipwatch")
		} else {
			dir = ".ipwatch"
		}
	}
	dataDir = dir
	cfgFile = filepath.Join(dir, "config.json")
	histFile = filepath.Join(dir, "history.json")
	geoFile = filepath.Join(dir, "geo.json")
	legacyFile = filepath.Join(dir, "ipwatch.json")
}

func loadStore() *Store {
	s := &Store{Interval: defaultInterval, Geo: map[string]Geo{}}

	var cfg Config
	cfgOK := false
	if b, err := os.ReadFile(cfgFile); err == nil {
		if json.Unmarshal(stripBOM(b), &cfg) == nil {
			cfgOK = true
		}
	}
	var hist History
	histOK := false
	if b, err := os.ReadFile(histFile); err == nil {
		if json.Unmarshal(stripBOM(b), &hist) == nil {
			histOK = true
		}
	}
	var cache GeoCache
	if b, err := os.ReadFile(geoFile); err == nil {
		if json.Unmarshal(stripBOM(b), &cache) == nil && cache.Geo != nil {
			s.Geo = cache.Geo
		}
	}

	if histOK {
		s.Sessions = hist.Sessions
		s.Updated = hist.Updated
	}
	if cfgOK {
		s.Interval = cfg.Interval
		s.CloseAction = cfg.CloseAction
		s.Lang = cfg.Lang
		s.Theme = cfg.Theme
		if cfg.Proxy != nil {
			s.ProxyHost = cfg.Proxy.Host
			s.ProxyPort = cfg.Proxy.Port
			s.ProxyType = cfg.Proxy.Type
		}
	}

	// 旧版本只有单个 ipwatch.json：读出来拆成三个文件，原文件留作备份
	if !histOK && !cfgOK {
		migrateLegacy(s)
	}

	if s.Geo == nil {
		s.Geo = map[string]Geo{}
	}
	s.Interval = clampInterval(s.Interval)
	if !cfgOK {
		s.cfgDirty = true
	}
	return s
}

// migrateLegacy 兼容老版本的 ~/.ipwatch/ipwatch.json（sessions/interval/geo/closeAction 混在一个文件里）
func migrateLegacy(s *Store) {
	b, err := os.ReadFile(legacyFile)
	if err != nil {
		return
	}
	var old struct {
		Sessions    []Session      `json:"sessions"`
		Interval    int            `json:"interval"`
		Geo         map[string]Geo `json:"geo"`
		Updated     int64          `json:"updated"`
		CloseAction string         `json:"closeAction"`
	}
	if json.Unmarshal(b, &old) != nil {
		return
	}
	if len(old.Sessions) > 0 {
		s.Sessions = old.Sessions
		s.Updated = old.Updated
	}
	if old.Interval > 0 {
		s.Interval = old.Interval
	}
	if old.Geo != nil {
		s.Geo = old.Geo
		s.geoDirty = true
	}
	s.CloseAction = old.CloseAction
	s.cfgDirty = true
	tr("migrate legacy: sessions=%d interval=%d", len(s.Sessions), old.Interval)

	// 先落新文件，成功后再把老文件改名备份（改名失败也不重复迁移）
	saveStore(s)
	_ = os.Rename(legacyFile, legacyFile+".v1.bak")
}

// stripBOM 去掉记事本等编辑器写进去的 UTF-8 BOM，否则整个 config.json 会被当成解析失败
func stripBOM(b []byte) []byte {
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		return b[3:]
	}
	return b
}

func clampInterval(v int) int {
	if v == 0 {
		return defaultInterval
	}
	if v < minInterval {
		return minInterval
	}
	if v > maxInterval {
		return maxInterval
	}
	return v
}

func saveStore(s *Store) {
	_ = os.MkdirAll(dataDir, 0o700)
	s.Updated = time.Now().Unix()

	// 历史记录每次都写（它随时在变，也是最不能丢的）
	writeJSON(histFile, History{Schema: schemaVersion, Updated: s.Updated, Sessions: s.Sessions})
	if s.cfgDirty {
		var pc *ProxyCfg
		if s.ProxyPort > 0 {
			pc = &ProxyCfg{Host: s.ProxyHost, Port: s.ProxyPort, Type: s.ProxyType}
		}
		if writeJSON(cfgFile, Config{Schema: schemaVersion, Interval: s.Interval,
			CloseAction: s.CloseAction, Lang: s.Lang, Theme: s.Theme, Proxy: pc}) {
			s.cfgDirty = false
		}
	}
	if s.geoDirty {
		if writeJSON(geoFile, GeoCache{Schema: schemaVersion, Geo: s.Geo}) {
			s.geoDirty = false
		}
	}
}

// writeJSON 先写临时文件再改名，避免写一半断电把文件写坏
func writeJSON(path string, v any) bool {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return false
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return false
	}
	return os.Rename(tmp, path) == nil
}

// setInterval 改间隔并落盘（调用者需持有 storeMu 或处于 UI 线程）
func setInterval(v int) {
	storeMu.Lock()
	defer storeMu.Unlock()
	store.Interval = clampInterval(v)
	store.cfgDirty = true
	saveStore(store)
}

// setCloseAction 记住关闭行为并落盘
func setCloseAction(v string) {
	storeMu.Lock()
	defer storeMu.Unlock()
	store.CloseAction = v
	store.cfgDirty = true
	saveStore(store)
}

// savePrefs 把语言 / 主题写进 config.json（跟历史和间隔放在同一个目录，升级不丢）
func savePrefs(lang, theme string) {
	storeMu.Lock()
	defer storeMu.Unlock()
	store.Lang = lang
	store.Theme = theme
	store.cfgDirty = true
	saveStore(store)
}

// ---------------------------------------------------------------- 记录与判定

type Result struct {
	IP          string
	Start       int64
	End         int64
	Checks      int
	TimesBefore int
	LastUsed    *Session
	TotalIPs    int
	TotalSess   int
	Agree       int
	OK          int
	Geo         Geo
	NewSess     bool
	GapBefore   int64
	Err         string
	ErrDetail   string
	TS          int64
}

// check 采一次 IP 并落库，返回完整状态。
func check() Result {
	tr("detect begin")
	d := detectIPv4()
	tr("detect end ip=%q agree=%d/%d errs=%d", d.ip, d.agree, d.ok, len(d.errs))
	if d.ip == "" {
		detail := "所有源都没返回 IPv4"
		if len(d.errs) > 0 {
			detail = d.errs[0]
			if len(detail) > 90 {
				detail = detail[:90]
			}
		}
		return Result{Err: "网络检测失败，未能确定公网 IPv4", ErrDetail: detail, Agree: d.agree, OK: d.ok}
	}

	now := time.Now().Unix()

	storeMu.Lock()
	s := store
	var prev *Session
	if len(s.Sessions) > 0 {
		prev = &s.Sessions[len(s.Sessions)-1]
	}
	var gap int64 = -1
	newSess := true
	if prev != nil && prev.IP == d.ip {
		gap = now - prev.End
		prev.End = now
		prev.Checks++
		newSess = false
	} else {
		s.Sessions = append(s.Sessions, Session{IP: d.ip, Start: now, End: now, Checks: 1})
	}
	cur := s.Sessions[len(s.Sessions)-1]

	// 统计这个 IP 以前出现过的次数 / 最近一次
	timesBefore := 0
	var lastUsed *Session
	for i := len(s.Sessions) - 2; i >= 0; i-- {
		if s.Sessions[i].IP == d.ip {
			timesBefore++
			if lastUsed == nil {
				l := s.Sessions[i]
				lastUsed = &l
			}
		}
	}
	uniq := map[string]bool{}
	for _, ss := range s.Sessions {
		uniq[ss.IP] = true
	}

	geo, cached := s.Geo[geoKey(d.ip)]
	if !cached {
		storeMu.Unlock()
		tr("geo begin %s", d.ip)
		g, ok := fetchGeo(d.ip)
		tr("geo end ok=%v", ok)
		storeMu.Lock()
		if ok {
			s.Geo[geoKey(d.ip)] = g
			geo = g
			s.geoDirty = true
		}
	}

	r := Result{
		IP: d.ip, Start: cur.Start, End: cur.End, Checks: cur.Checks,
		TimesBefore: timesBefore, LastUsed: lastUsed,
		TotalIPs: len(uniq), TotalSess: len(s.Sessions),
		Agree: d.agree, OK: d.ok, Geo: geo, NewSess: newSess,
		GapBefore: gap, TS: now,
	}
	tr("save begin")
	saveStore(s)
	tr("save end")
	storeMu.Unlock()
	return r
}

// history 返回最近 n 段记录（新→旧）。
type histRow struct {
	IP    string
	Start int64
	End   int64
	Count int
}

func history(n int) []histRow {
	storeMu.Lock()
	defer storeMu.Unlock()
	s := store
	counts := map[string]int{}
	for _, ss := range s.Sessions {
		counts[ss.IP]++
	}
	var rows []histRow
	for i := len(s.Sessions) - 1; i >= 0 && len(rows) < n; i-- {
		ss := s.Sessions[i]
		rows = append(rows, histRow{ss.IP, ss.Start, ss.End, counts[ss.IP]})
	}
	return rows
}

// ---------------------------------------------------------------- 格式化

func fmtDur(sec int64) string {
	if sec < 0 {
		sec = 0
	}
	d := sec / 86400
	h := (sec % 86400) / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if d > 0 {
		return fmt.Sprintf(T("dur.day")+" %02d:%02d:%02d", d, h, m, s)
	}
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func fmtDurShort(sec int64) string {
	if sec < 0 {
		sec = 0
	}
	d := sec / 86400
	h := (sec % 86400) / 3600
	m := (sec % 3600) / 60
	var p []string
	if d > 0 {
		p = append(p, Tf("dur.day", d))
	}
	if h > 0 {
		p = append(p, Tf("dur.hour", h))
	}
	if m > 0 && d == 0 {
		p = append(p, Tf("dur.min", m))
	}
	if len(p) == 0 {
		return T("dur.less1")
	}
	return strings.Join(p, " ")
}

func fmtTS(ts int64) string {
	if ts == 0 {
		return "—"
	}
	return time.Unix(ts, 0).Format("01-02 15:04:05")
}

func fmtTimeOnly(ts int64) string {
	return time.Unix(ts, 0).Format("15:04:05")
}

func (r Result) verdict() (key, sub string, used bool) {
	if r.TimesBefore == 0 {
		return T("badge.new"), T("badge.new_sub"), false
	}
	key = Tf("badge.used", r.TimesBefore+1)
	if r.LastUsed != nil {
		span := fmtDurShort(r.LastUsed.End - r.LastUsed.Start)
		sub = Tf("badge.used_sub", fmtTS(r.LastUsed.Start), fmtTS(r.LastUsed.End), span)
	}
	return key, sub, true
}
