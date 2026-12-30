package main

import (
	"fmt"
	"os"
	"strings"
)

// 多语言：中文 / English / 日本語 / 한국어
//
// 语言存在 config.json 的 lang 字段；"auto" 表示跟随系统。
// 所有界面文案都通过 T("key") / Tf("key", args...) 取，新增语言只要在 catalog 里补一列。

type langCode string

const (
	langAuto langCode = "auto"
	langZH   langCode = "zh"
	langEN   langCode = "en"
	langJA   langCode = "ja"
	langKO   langCode = "ko"
)

var langOrder = []langCode{langZH, langEN, langJA, langKO}

// curLang 是当前实际生效的语言（auto 已被解析成具体语言）
var curLang = langZH

// langSetting 是配置里写的值，可能是 auto
var langSetting = langAuto

func langIndex(l langCode) int {
	for i, c := range langOrder {
		if c == l {
			return i
		}
	}
	return 0
}

func normLang(s string) langCode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "zh", "zh-cn", "zh-hans", "cn", "chinese":
		return langZH
	case "en", "en-us", "en-gb", "english":
		return langEN
	case "ja", "jp", "japanese":
		return langJA
	case "ko", "kr", "korean":
		return langKO
	case "auto", "":
		return langAuto
	}
	return langAuto
}

// detectSystemLang 按系统语言猜一个（平台相关实现在各 platform 文件里）
func detectSystemLang() langCode {
	l := strings.ToLower(os.Getenv("LANG") + os.Getenv("LC_ALL") + os.Getenv("LANGUAGE"))
	switch {
	case strings.Contains(l, "zh"):
		return langZH
	case strings.Contains(l, "ja"):
		return langJA
	case strings.Contains(l, "ko"):
		return langKO
	case strings.Contains(l, "en"):
		return langEN
	}
	return systemLang() // 平台实现：Windows 查 GetUserDefaultUILanguage，macOS 查 AppleLocale
}

func setLang(s string) {
	langSetting = normLang(s)
	if langSetting == langAuto {
		curLang = detectSystemLang()
	} else {
		curLang = langSetting
	}
}

// T 取一条文案
func T(key string) string {
	if v, ok := catalog[key]; ok {
		return v[langIndex(curLang)]
	}
	return key
}

// Tf 取一条带占位符的文案
func Tf(key string, args ...any) string {
	s := T(key)
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, args...)
}

// countsText 「N 个不同 IP · M 段记录」，英文要处理单复数
func countsText(ips, sess int) string {
	if curLang == langEN {
		return fmt.Sprintf("%d IP%s · %d session%s", ips, plural(ips, "", "s"), sess, plural(sess, "", "s"))
	}
	return Tf("hist.counts", ips, sess)
}

// 每行：[中文, English, 日本語, 한국어]
var catalog = map[string][4]string{
	// 通用
	"app.name":      {"IPWatch", "IPWatch", "IPWatch", "IPWatch"},
	"app.tagline":   {"公网 IPv4 使用时长 · 是否用过", "public IPv4 uptime · have I used it", "公衆 IPv4 の利用時間 · 使用済みか", "공인 IPv4 사용 시간 · 사용 이력"},
	"unit.second":   {"秒", "s", "秒", "초"},
	"common.dash":   {"—", "—", "—", "—"},
	"common.ip":     {"IP", "IP", "IP", "IP"},
	"common.always": {"—", "—", "—", "—"},

	// 顶栏
	"top.interval":      {"检测间隔", "Interval", "確認間隔", "확인 간격"},
	"top.status_busy":   {"正在查询公网 IP…", "Checking public IP…", "公衆 IP を確認中…", "공인 IP 확인 중…"},
	"top.status_tick":   {"每 %ds 自动检测 · 下次 %ds", "every %ds · next in %ds", "%d 秒ごと · 次回 %d 秒", "%d초마다 · 다음 %d초"},
	"top.only_ipv4":     {"只跟踪 IPv4", "IPv4 only", "IPv4 のみ", "IPv4 전용"},
	"top.sources_agree": {"上次检测 %s · %d/%d 个源一致", "last check %s · %d/%d sources agree", "前回 %s · %d/%d ソース一致", "마지막 확인 %s · %d/%d 소스 일치"},

	// 主卡
	"card.ip_placeholder": {"— — — . — — —", "— — — . — — —", "— — — . — — —", "— — — . — — —"},
	"card.use":            {"本次使用时长", "This session", "今回の利用時間", "이번 사용 시간"},
	"card.first":          {"首次检测", "First seen", "初回検出", "최초 감지"},
	"card.geo":            {"归属", "Location", "所在地", "위치"},

	// 徽章
	"badge.new":       {"全新 IP", "New IP", "新しい IP", "새 IP"},
	"badge.new_sub":   {"从未出现过，可以放心用", "never seen before", "初めての IP です", "처음 보는 IP입니다"},
	"badge.used":      {"用过 · 第 %d 次", "Seen before · #%d", "使用済み · %d 回目", "사용 이력 · %d번째"},
	"badge.used_sub":  {"上次 %s → %s（用了 %s）", "last %s → %s (%s)", "前回 %s → %s（%s）", "지난번 %s → %s (%s)"},
	"badge.fail":      {"检测失败", "Check failed", "確認失敗", "확인 실패"},
	"badge.fail_hint": {"换个网络或稍后再试", "try another network or retry later", "別の回線か時間をおいて再試行", "다른 네트워크에서 다시 시도"},
	"badge.waiting":   {"等待检测", "Waiting", "待機中", "대기 중"},

	// 历史表
	"hist.title":     {"最近记录", "Recent sessions", "最近の記録", "최근 기록"},
	"hist.col_ip":    {"IP", "IP", "IP", "IP"},
	"hist.col_kind":  {"类型", "Type", "種別", "유형"},
	"hist.col_state": {"状态", "State", "状態", "상태"},
	"hist.col_dur":   {"使用时长", "Duration", "利用時間", "사용 시간"},
	"hist.col_when":  {"起止时间", "From → to", "期間", "기간"},
	"hist.once":      {"仅此一次", "once", "1 回のみ", "1회만"},
	"hist.used":      {"用过 · 第 %d 次", "used · #%d", "使用済み · %d 回目", "사용 · %d번째"},
	"hist.counts":    {"%d 个不同 IP · %d 段记录", "%d IPs · %d sessions", "%d 個の IP · %d 件", "%d개 IP · %d개 기록"},
	"hist.observed":  {" · 第 %d 次观测", " · check #%d", " · %d 回目の観測", " · %d번째 관측"},

	// 记录类型（最近记录表里的「类型」列）
	"kind.direct": {"直连", "Direct", "直結", "직결"},
	"kind.proxy":  {"代理", "Proxy", "プロキシ", "프록시"},

	// 按钮
	"btn.detect": {"立即检测", "Check now", "今すぐ確認", "지금 확인"},
	"btn.copy":   {"复制 IP", "Copy IP", "IP をコピー", "IP 복사"},
	"btn.open":   {"打开数据目录", "Open data folder", "データフォルダ", "데이터 폴더"},
	"btn.proxy":  {"代理配置", "Proxy", "プロキシ", "프록시"},

	// 关闭询问
	"ask.title":     {"关闭 IPWatch？", "Close IPWatch?", "IPWatch を閉じますか？", "IPWatch를 닫을까요?"},
	"ask.line1":     {"收进托盘：继续每 %ds 检测，随时从托盘唤回窗口。", "In tray: keep checking every %ds; reopen from the tray icon.", "トレイへ収納：%d 秒ごとに確認を続けます（トレイから再表示）。", "트레이로: %d초마다 계속 확인하고 트레이에서 다시 열 수 있습니다."},
	"ask.line1_mac": {"收进菜单栏：继续每 %ds 检测，点菜单栏图标随时唤回窗口。", "In menu bar: keep checking every %ds; reopen from the menu bar icon.", "メニューバーへ：%d 秒ごとに確認を続けます（メニューバーから再表示）。", "메뉴 막대로: %d초마다 계속 확인하고 메뉴 막대에서 다시 열 수 있습니다."},
	"ask.line2":     {"直接退出：停止监控（历史记录会保留）。", "Quit: stop monitoring (history is kept).", "終了：監視を停止します（履歴は保持）。", "종료: 모니터링을 중지합니다 (기록은 유지)."},
	"ask.remember":  {"记住这次选择，以后不再询问（托盘菜单可重置）。", "Remember this choice (resettable from the tray menu).", "この選択を記憶します（トレイメニューでリセット可）。", "이 선택을 기억합니다 (트레이 메뉴에서 초기화 가능)."},
	"ask.tray":      {"收进托盘", "Keep in tray", "トレイへ収納", "트레이로"},
	"ask.tray_mac":  {"收进菜单栏", "Keep in menu bar", "メニューバーへ", "메뉴 막대로"},
	"ask.quit":      {"退出程序", "Quit", "終了", "종료"},

	// 托盘 / 菜单栏
	"tray.show":      {"显示窗口", "Show window", "ウィンドウを表示", "창 표시"},
	"tray.copy":      {"复制当前 IP", "Copy current IP", "現在の IP をコピー", "현재 IP 복사"},
	"tray.open":      {"打开数据目录", "Open data folder", "データフォルダを開く", "데이터 폴더 열기"},
	"tray.reset":     {"关闭时重新询问", "Ask again on close", "閉じる時に再確認", "닫을 때 다시 묻기"},
	"tray.quit":      {"退出", "Quit", "終了", "종료"},
	"tray.tip_title": {"IPWatch 还在后台运行", "IPWatch is still running", "IPWatch はバックグラウンドで動作中", "IPWatch가 백그라운드에서 실행 중"},
	"tray.tip_msg":   {"点了关闭只是收进托盘，监控不会停；右键托盘图标可以退出。", "Closing only hides it to the tray; monitoring continues. Right-click the tray icon to quit.", "閉じてもトレイに収納されるだけで監視は継続します。右クリックで終了できます。", "닫아도 트레이로 숨겨질 뿐 모니터링은 계속됩니다. 트레이 아이콘 우클릭으로 종료하세요."},
	"tray.lang":      {"语言", "Language", "言語", "언어"},
	"tray.theme":     {"主题", "Theme", "テーマ", "테마"},

	// 主题
	"theme.auto":  {"跟随系统", "System", "システムに従う", "시스템 설정"},
	"theme.dark":  {"暗黑", "Dark", "ダーク", "다크"},
	"theme.light": {"明亮", "Light", "ライト", "라이트"},

	// 语言名（各语言都显示自己的写法）
	"lang.zh": {"中文", "中文", "中文", "中文"},
	"lang.en": {"English", "English", "English", "English"},
	"lang.ja": {"日本語", "日本語", "日本語", "日本語"},
	"lang.ko": {"한국어", "한국어", "한국어", "한국어"},

	// 时长
	"dur.day":   {"%d 天", "%dd", "%d 日", "%d일"},
	"dur.hour":  {"%d 小时", "%dh", "%d 時間", "%d시간"},
	"dur.min":   {"%d 分", "%dm", "%d 分", "%d분"},
	"dur.less1": {"不到 1 分", "<1m", "1 分未満", "1분 미만"},
	"dur.probe": {"程序停跑 %s（期间 IP 未变）", "app was off for %s (IP unchanged)", "アプリ停止 %s（IP は変化なし）", "앱 중지 %s (IP 변화 없음)"},

	// 错误
	"err.detect": {"网络检测失败，未能确定公网 IPv4", "could not determine the public IPv4 address", "公衆 IPv4 を特定できませんでした", "공인 IPv4를 확인하지 못했습니다"},
	"err.nosrc":  {"所有源都没返回 IPv4", "no source returned an IPv4 address", "どのソースも IPv4 を返しませんでした", "어떤 소스도 IPv4를 반환하지 않았습니다"},

	// 命令行
	"cli.title":         {"IPWatch — 公网 IPv4 使用时间 / 是否用过", "IPWatch — public IPv4 uptime / seen before", "IPWatch — 公衆 IPv4 の利用時間 / 使用履歴", "IPWatch — 공인 IPv4 사용 시간 / 사용 이력"},
	"cli.cur_ip":        {"当前公网 IP", "public IP", "現在の公衆 IP", "현재 공인 IP"},
	"cli.geo":           {"归属", "location", "所在地", "위치"},
	"cli.session":       {"本次使用", "this session", "今回の利用", "이번 사용"},
	"cli.first":         {"首次检测", "first seen", "初回検出", "최초 감지"},
	"cli.verdict":       {"检测结果", "verdict", "判定", "판정"},
	"cli.total":         {"累计", "totals", "累計", "누적"},
	"cli.just_now":      {"刚刚开始", "just started", "たった今開始", "방금 시작"},
	"cli.list_head":     {"共 %d 个 IP，按最近使用排序：", "%d IPs, most recent first:", "%d 個の IP（新しい順）：", "IP %d개, 최근 순:"},
	"cli.list_col":      {"IP                次数      累计时长              最近区间", "IP                uses      total time            last range", "IP                回数      累計時間              直近の期間", "IP                횟수      누적 시간             최근 기간"},
	"cli.interval_set":  {"检测间隔已设为 %d 秒", "interval set to %ds", "確認間隔を %d 秒に設定しました", "확인 간격을 %d초로 설정했습니다"},
	"cli.help_gui":      {"打开窗口", "open the window", "ウィンドウを開く", "창 열기"},
	"cli.help_cli":      {"命令行输出一次", "print one report and exit", "1 回だけ出力", "한 번 출력"},
	"cli.help_watch":    {"控制台常驻监控", "console mode, prints on IP change", "コンソールで常駐監視", "콘솔 상주 모니터링"},
	"cli.help_list":     {"历史汇总", "summary of every IP seen", "履歴の集計", "기록 요약"},
	"cli.help_interval": {"设置检测间隔（秒）", "set polling interval (seconds)", "確認間隔を設定（秒）", "확인 간격 설정(초)"},
	"cli.help_lang":     {"界面语言：zh / en / ja / ko", "UI language: zh / en / ja / ko", "表示言語：zh / en / ja / ko", "인터페이스 언어: zh / en / ja / ko"},
	"cli.help_theme":    {"主题：auto / dark / light", "theme: auto / dark / light", "テーマ：auto / dark / light", "테마: auto / dark / light"},
	"cli.no_gui":        {"这个平台没有图形界面，已直接输出一次报告。", "no GUI on this platform — printed one report instead.", "このプラットフォームには GUI がありません。1 回分のレポートを出力しました。", "이 플랫폼에는 GUI가 없습니다. 보고서를 한 번 출력했습니다."},
	"cli.hint_args":     {"可用参数：--cli（看一次）、--watch（常驻监控）、--list（历史汇总）。", "options: --cli, --watch, --list.", "オプション：--cli / --watch / --list。", "옵션: --cli, --watch, --list."},
	"cli.totals_line":   {"%d 个不同 IP / %d 段使用记录%s", "%d IPs / %d sessions%s", "%d 個の IP / %d 件の記録%s", "%d개 IP / %d개 기록%s"},
	"cli.totals_en":     {"%d IP%s / %d session%s%s", "%d IP%s / %d session%s%s", "%d IP%s / %d session%s%s", "%d IP%s / %d session%s%s"},
	"cli.list_head_en":  {"%d IP%s, most recent first:", "%d IP%s, most recent first:", "%d IP%s, most recent first:", "%d IP%s, most recent first:"},
	"cli.no_records":    {"还没有任何记录。先跑一次 --cli。", "No records yet — run --cli once first.", "記録がありません。まず --cli を実行してください。", "기록이 없습니다. 먼저 --cli를 실행하세요."},
	"cli.multi":         {"多次", "repeat", "複数回", "여러 번"},
	"cli.watch_head":    {"%s 监控中，每 %ds 检测一次，Ctrl+C 退出", "%s watching, every %ds, Ctrl+C to stop", "%s 監視中・%d 秒ごと・Ctrl+C で終了", "%s 모니터링 중 · %d초마다 · Ctrl+C 종료"},
	"cli.watch_fail":    {"检测失败：", "check failed: ", "確認失敗：", "확인 실패: "},
	"cli.watch_new":     {"新 IP", "new IP", "新しい IP", "새 IP"},
	"cli.watch_boot":    {"启动", "start", "起動", "시작"},
	"cli.elapsed":       {"已用 %s", "up %s", "経過 %s", "%s 사용"},

	// 代理配置
	"proxy.title":        {"代理配置", "Proxy settings", "プロキシ設定", "프록시 설정"},
	"proxy.badge_off":    {"代理 未启用", "Proxy off", "プロキシ 未設定", "프록시 미설정"},
	"proxy.badge_busy":   {"代理 %s 检测中…", "Proxy %s checking…", "プロキシ %s 確認中…", "프록시 %s 확인 중…"},
	"proxy.badge_ok":     {"代理 %s %s · 出口 %s", "Proxy %s %s · exit %s", "プロキシ %s %s · 出口 %s", "프록시 %s %s · 출구 %s"},
	"proxy.badge_fail":   {"代理 %s 不可用", "Proxy %s unavailable", "プロキシ %s 利用不可", "프록시 %s 사용 불가"},
	"proxy.badge_same":   {"出口=直连", "exit=direct", "出口＝直結", "출구=직결"},
	"proxy.badge_diff":   {"已生效", "on", "有効", "적용됨"},
	"proxy.show":         {"在主界面显示", "Show on main window", "メイン画面に表示", "메인 화면에 표시"},
	"proxy.same":         {"与直连相同（分流规则走了直连，或代理未生效）", "same as direct (rule-based bypass, or proxy not in effect)", "直結と同じ（ルールで直結、または未適用）", "직결과 동일 (규칙상 직결 또는 미적용)"},
	"proxy.diff":         {"与直连不同，代理已生效", "differs from direct — proxy in effect", "直結と異なる（プロキシ有効）", "직결과 다름 (프록시 적용됨)"},
	"proxy.type":         {"类型", "Type", "種別", "유형"},
	"proxy.type_auto":    {"自动", "Auto", "自動", "자동"},
	"proxy.host":         {"IP", "IP", "IP", "IP"},
	"proxy.port":         {"端口", "Port", "ポート", "포트"},
	"proxy.user":         {"用户名", "Username", "ユーザー", "사용자"},
	"proxy.pass":         {"密码", "Password", "パスワード", "비밀번호"},
	"proxy.optional":     {"可留空", "optional", "空欄可", "비워도 됨"},
	"proxy.busy":         {"检测中…", "checking…", "確認中…", "확인 중…"},
	"proxy.sys":          {"系统代理：%s", "system proxy: %s", "システムプロキシ：%s", "시스템 프록시: %s"},
	"proxy.fill":         {"自动检测并回填", "Detect & fill", "自動検出して入力", "자동 감지 후 채우기"},
	"proxy.save":         {"保存并检测", "Save & check", "保存して確認", "저장 후 확인"},
	"proxy.cancel":       {"取消", "Cancel", "キャンセル", "취소"},
	"proxy.scanning":     {"正在检测本机常见端口…", "probing common local ports…", "ローカルの定番ポートを検出中…", "로컬 상용 포트 감지 중…"},
	"proxy.scanned":      {"已回填 %d 个候选中最近的一个：%s", "filled the nearest of %d found: %s", "検出 %d 件のうち直近を入力：%s", "발견 %d개 중 가장 가까운 항목 입력: %s"},
	"proxy.scanned_none": {"没检测到本机代理，请手动填 IP 和端口", "no local proxy found — enter IP and port manually", "ローカルプロキシ未検出。IP とポートを入力してください", "로컬 프록시 없음 — IP와 포트를 입력하세요"},
	"proxy.bad_port":     {"端口不对：填 1–65535 的数字", "bad port: use a number in 1–65535", "ポート不正：1〜65535 の数字", "포트 오류: 1–65535 숫자"},
	"proxy.bad_addr":     {"地址不对：填 127.0.0.1:7890 或 7890", "bad address: use 127.0.0.1:7890 or 7890", "アドレス不正：127.0.0.1:7890 か 7890", "주소 형식 오류: 127.0.0.1:7890 또는 7890"},
	"proxy.exit":         {"出口", "exit", "出口", "출구"},
	"proxy.direct":       {"直连", "direct", "直結", "직결"},
	"proxy.lat":          {"握手 %dms", "handshake %dms", "ハンドシェイク %dms", "핸드셰이크 %dms"},
	"proxy.usable":       {"可用", "reachable", "利用可", "사용 가능"},
	"proxy.unusable":     {"不可用", "unreachable", "利用不可", "사용 불가"},
	"proxy.err_refused":  {"连接被拒绝（端口没在监听）", "connection refused (nothing listening)", "接続拒否（待ち受けなし）", "연결 거부 (수신 대기 없음)"},
	"proxy.err_timeout":  {"连接超时", "connection timed out", "接続タイムアウト", "연결 시간 초과"},
	"proxy.err_dns":      {"地址解析失败", "could not resolve the address", "アドレス解決に失敗", "주소 확인 실패"},
	"proxy.err_auth":     {"代理要求认证", "the proxy wants authentication", "認証が必要です", "인증이 필요합니다"},
	"proxy.err_other":    {"连接失败", "connection failed", "接続に失敗", "연결 실패"},
	"proxy.err_proto":    {"协议无法识别（既不是 HTTP 也不是 SOCKS5）", "unknown protocol (neither HTTP nor SOCKS5)", "プロトコル不明（HTTP でも SOCKS5 でもない）", "프로토콜 식별 불가 (HTTP/SOCKS5 아님)"},
	"proxy.err_noexit":   {"能连上但出不了外网（可能需要认证）", "connects but no internet (auth required?)", "接続は可だが外網に出られません（認証？）", "연결되지만 인터넷 불가 (인증 필요?)"},
	"tray.proxy":         {"代理配置…", "Proxy settings…", "プロキシ設定…", "프록시 설정…"},

	"cli.proxy":           {"代理", "proxy", "プロキシ", "프록시"},
	"cli.lat":             {"握手", "handshake", "ハンドシェイク", "핸드셰이크"},
	"cli.proxy_none":      {"没有找到本机代理", "no local proxy found", "ローカルプロキシなし", "로컬 프록시 없음"},
	"cli.proxy_recorded":  {"已记入最近记录，类型：代理", "recorded in recent sessions as proxy", "最近の記録に「プロキシ」として記録しました", "최근 기록에 프록시로 저장됨"},
	"cli.help_proxy":      {"检测代理（例 127.0.0.1:7890，可带 user:pass@）", "check a proxy, e.g. 127.0.0.1:7890 (user:pass@ allowed)", "プロキシ確認（例 127.0.0.1:7890、user:pass@ も可）", "프록시 확인 (예 127.0.0.1:7890, user:pass@ 가능)"},
	"cli.help_proxy_scan": {"扫描本机常见代理端口", "scan common local proxy ports", "ローカルの定番ポートを走査", "로컬 상용 프록시 포트 검색"},
}
