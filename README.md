# IPWatch

中文 · [English](README.en.md)

**一个只干三件事的小工具：看当前公网 IPv4、看这个 IP 用了多久、看它以前有没有被用过。**

每天手动重启光猫换 IP 的人都懂那种不确定：新 IP 到底是干净的，还是前几天已经用过、可能被某些站记住过？
IPWatch 常驻托盘（macOS 是菜单栏），IP 一换立刻记一笔，下次再撞上同一个 IP 时直接告诉你「上次是几号几点到几点、用了多久、一共来过几次」。

- Windows 单文件 exe，**6 MB**，双击即用，无需安装、无需运行库
- macOS 是 `IPWatch.app`，双击打开，菜单栏常驻
- 零第三方依赖，只跟踪 **IPv4**
- 中文 / English / 日本語 / 한국어 四种界面，跟随系统或手动切换
- 主题：跟随系统 / 暗黑 / 明亮
- 使用时长秒级跳动，不用开浏览器
- **代理检测**：填 `127.0.0.1:7890`（Clash）或 `1080`（SOCKS5）这类本机代理，一次看清协议、握手延迟、出口 IP，以及它和直连是不是同一个地址

---

## 截图（Windows 版）

**撞上老 IP 时**，红色徽章直接告诉你上次是哪一段、用了多久：

![用过 · 第 2 次](assets/screenshot-used.png)

**全新 IP**，绿色徽章，可以放心用：

![全新 IP](assets/screenshot.png)

**第一次点 ✕** 会问你收进托盘还是退出（选完记住，以后不再问）：

![关闭询问](assets/screenshot-dialog.png)

**英文界面 + 明亮主题**（语言和主题都在托盘菜单里切）：

![English + light](assets/screenshot-en-light.png)

**代理检测**：填本机代理地址（`127.0.0.1:7890`、`1080` 都行），自动认 HTTP / SOCKS5，测握手延迟和出口 IP，再告诉你这个出口和直连是不是同一个：

![代理检测](assets/screenshot-proxy.png)

---

## 下载与安装

到 [Releases](https://github.com/84hero/IPWatch/releases) 下对应平台的包：

| 平台 | 包里是什么 | 怎么用 |
|---|---|---|
| Windows 10/11 x64 | `IPWatch-windows-amd64.zip` → `IPWatch.exe` | 解压后双击。首次可能被 SmartScreen 拦一下（程序没有代码签名），点「更多信息 → 仍要运行」 |
| macOS 11+（Intel / Apple Silicon 通用） | `IPWatch-macos-universal.zip` → `IPWatch.app` | 解压后把 `IPWatch.app` 拖进「应用程序」，双击打开 |
| Linux x64 | `IPWatch-linux-amd64.zip` → `ipwatch` | 只有命令行：`./ipwatch --cli` |

**macOS 首次打开被系统拦下**是正常的（没买 Apple 开发者证书，无法公证）。任选一种放行：

- 右键点 `IPWatch.app` → 打开 → 再点「打开」；
- 或者执行一次：

```bash
xattr -dr com.apple.quarantine /Applications/IPWatch.app
```

**开机自启**：Windows 把 exe 的快捷方式丢进 `shell:startup`；macOS 在「系统设置 → 通用 → 登录项」里加入 `IPWatch`。

---

## 界面怎么用

- 顶上一个 IP、一个徽章：**全新 IP**（绿）= 这个地址从没出现过；**用过 · 第 N 次**（红）= 以前来过，下面一行写着上次的起止时间和用了多久。
- 三张卡片：本次使用时长、首次检测时间、归属地/运营商。
- 一行**代理**：未配置时显示「未启用 · 点这里设置」，配好之后显示 `地址 · 协议 · 出口 IP`，并写明这个出口跟直连是不是同一个 —— 点这行打开代理检测面板。
- 「最近记录」：最近 7 段，每段带次数、时长、起止时间。
- 右下三个按钮：**立即检测**、**复制 IP**、**打开数据目录**。
- 右上角 `− 15 +` 改检测间隔（3–3600 秒），改完立刻生效并记住，下次启动还是这个值。
- 关窗口：第一次问「收进托盘 / 退出」，选完记住；之后点 ✕ 直接按你选的方式执行。托盘菜单里可以「重置关闭询问」。
- 托盘（macOS 菜单栏）图标：左键唤回窗口，右键菜单有显示、复制 IP、打开数据目录、**语言**、**主题**、重置关闭询问、退出。
- 语言：中文 / English / 日本語 / 한국어，选了立刻生效并记住。第一次启动默认**跟随系统语言**，认不出就是英文。
- 主题：**跟随系统** / **暗黑** / **明亮**。「跟随系统」会跟着 Windows 深浅色模式、macOS 外观自动切。

窗口是固定尺寸、不能最大化，这是刻意的：布局坐标写死，字不会糊、不会错位。

---

## 数据存在哪里

固定目录，和程序放哪儿、装哪个版本都无关，**升级不会丢历史**：

| 系统 | 目录 |
|---|---|
| Windows | `%USERPROFILE%\.ipwatch\` |
| macOS / Linux | `~/.ipwatch/` |

目录里三个文件，各管一件事：

| 文件 | 内容 | 能不能删 |
|---|---|---|
| `history.json` | 每个 IP 的使用段（`ip` / 开始 / 结束 / 检测次数） | **别删**，删了就真没了 |
| `config.json` | 检测间隔、关闭行为、界面语言、主题、代理地址 | 删了会回到默认（15 秒、下次重新问、跟随系统、不探测代理） |
| `geo.json` | 归属地查询缓存（按 IP + 语言分开存） | 随便删，只会重新查一次 |

写盘是「先写 `.tmp` 再改名」，断电最多丢最后一次检测。想备份，复制 `history.json` 就够了。

从旧版本（单文件 `ipwatch.json`）升级上来时，第一次启动会自动拆成这三个文件，旧文件改名成 `ipwatch.json.v1.bak` 留底。

需要换目录（比如放到 U 盘）：设环境变量 `IPWATCH_HOME` 指过去即可。

---

## 命令行

Windows 的 exe 是 GUI 程序，但带了完整的命令行模式（macOS / Linux 也通用）：

```
IPWatch            打开窗口（macOS 双击 app 就是这条）
IPWatch --cli      输出一次报告就退出
IPWatch --watch    控制台常驻，IP 变了就打一行
IPWatch --list     所有用过的 IP 汇总
IPWatch --interval 30   把检测间隔改成 30 秒
IPWatch --lang en       界面语言：zh / en / ja / ko
IPWatch --theme dark    主题：auto / dark / light
IPWatch --proxy 127.0.0.1:7890   检测这个代理，并记进配置
IPWatch --proxy-scan             扫本机常见代理端口（7890 / 1080 / 10808 …）
```

`--cli` / `--watch` 可以重定向到文件，也可以接管道：

```powershell
.\IPWatch.exe --cli > ip.txt
```

配过代理之后，`--cli` 会在常规报告后面多打一段代理对比，一眼看出浏览器走代理时会看到哪个 IP。

---

## 它是怎么判断 IP 的

每轮同时问 5 个公共接口（`ip.3322.net`、`ipinfo.io/ip`、`ipv4.icanhazip.com`、`members.3322.org/dyndns/getip`、`ddns.oray.com/checkip`），**至少 2 个结果一致**才认，避免单个接口抽风被当成「换 IP」。

归属地和运营商走 `ip-api.com`，返回语言跟着界面语言走（中文界面就是中文城市名），按「IP + 语言」缓存，同一个 IP 同一种语言只查一次。

## 代理检测

重启光猫换的是**直连**出口，但浏览器如果挂着代理，网站看到的是代理的出口 IP —— 这两个经常不是一回事，容易搞混「我刚换的 IP 别人到底看不看得见」。代理检测就是把这个差值摊开给你看：

1. 点界面里的**代理**那一行（或托盘菜单「代理检测…」）打开面板；
2. 填 `127.0.0.1:7890`、`1080`，或者直接点**自动检测本机代理**（扫 7890 / 7891 / 7897 / 1080 / 10808 / 10809 / 8889 / 8080 等常见端口）；
3. 面板显示：协议（HTTP / SOCKS5 自动识别）、TCP 握手耗时、能不能用、**出口 IP** 及其归属地，以及这个出口跟直连是否一致。

看到的结果只有两种：

- **与直连不同** —— 代理是真的生效了，浏览器访问网站时对方看到的就是这个出口 IP；
- **与直连相同** —— 代理没在接管（规则模式走了直连、或者本来就是透明代理），网站看到的还是你的宽带 IP。

几条刻意的设计：

- **只探测、不改全局**：这项检测不会把整个程序的流量塞进代理，直连 IP 照常采、历史照常记；
- **历史只记直连 IP**：代理出口 IP 不写进 `history.json`，免得「我有几段记录」被代理的地址污染；
- 代理地址存在 `config.json` 的 `proxy` 字段里（`host` 默认 `127.0.0.1`），下次启动自动带上；
- 支持 SOCKS5（无认证）和 HTTP CONNECT 两种代理，握手是程序自己实现的，不引第三方库。

## 隐私

- 只往上面这几个接口发「我的 IP 是多少」这类查询，没有遥测、没有上报、不检查更新。
- 归属地查询会把**当前公网 IP** 发给 `ip-api.com`；不想发就断网跑，或把间隔拉长。
- 所有历史只存在你自己机器上那一个 `history.json` 里。
- 代理检测只在你自己点开面板时发生：请求会经你填的那个代理转发到同样这几个 IP 接口，出口 IP 的归属地同样查 `ip-api.com`；程序不会把这个地址发给任何第三方。

## 已知限制

- 只处理 IPv4；IPv6 不记录、不比较（重启光猫换的是 IPv4，IPv6 前缀对「有没有被用过」没意义）。
- 没有代码签名：Windows 会弹 SmartScreen，macOS 首次要手动放行一次。
- 5 个 IP 源都是免费公共接口，偶尔会抽风；全网断网时界面显示「检测失败」。
- 窗口固定尺寸，不可缩放、不可最大化。
- 主题「跟随系统」在 Windows 上是实时跟随；macOS 因为没接外观观察，系统换深浅色后重开一次窗口才生效。
- 代理检测面板目前只在 Windows 界面里；macOS / Linux 用 `--proxy` / `--proxy-scan` / `--cli` 三个参数完成同样的检测。
- 代理只支持本机或局域网可达的 **SOCKS5（无认证）** 与 **HTTP CONNECT**，带用户名密码的代理暂不支持。

---

## 自己编译

需要 Go 1.24+。Windows 不要 CGO；macOS 界面是 AppKit，需要 CGO（Xcode Command Line Tools）。

```powershell
# Windows
.\build.ps1                    # 出 IPWatch.exe
```

```bash
# macOS：编好二进制再打成 .app
CGO_ENABLED=1 GOOS=darwin go build -trimpath -ldflags "-s -w" -o ipwatch .
./packaging/macos/build-app.sh ./ipwatch 1.0.0 dist
```

没有 CGO 的 macOS 编译（`CGO_ENABLED=0`）也能过，只是会退化成命令行版。

## 许可证

[MIT](LICENSE)。用例、PR、issue 都欢迎。
