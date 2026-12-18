# 冒烟测试：启动一个隔离数据目录的实例，持续探活，然后验证关闭询问与退出
#
#   .\tools\smoke-test.ps1 [-Seconds 60]
#
# 判据：探活无超时、窗口全程存在、走完 WM_CLOSE 后仍响应、退出命令能让进程结束。

param(
    [int]$Seconds = 60
)

$ErrorActionPreference = "Continue"
$root = Split-Path -Parent $PSScriptRoot
$exe = Join-Path $root "IPWatch.exe"
if (-not (Test-Path $exe)) { throw "找不到 IPWatch.exe，先在仓库根目录执行 .\build.ps1" }

Add-Type @"
using System;
using System.Text;
using System.Runtime.InteropServices;
public class IPWatchProbe {
    public delegate bool EnumProc(IntPtr h, IntPtr l);
    [DllImport("user32.dll")] public static extern bool EnumWindows(EnumProc cb, IntPtr l);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern int GetClassName(IntPtr h, StringBuilder s, int n);
    [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
    [DllImport("user32.dll")] public static extern IntPtr SendMessageTimeout(IntPtr h, uint m, IntPtr w, IntPtr l, uint f, uint t, out IntPtr r);
    [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint m, IntPtr w, IntPtr l);

    public static IntPtr Find() {
        IntPtr found = IntPtr.Zero;
        EnumWindows((h, l) => {
            var sb = new StringBuilder(256);
            GetClassName(h, sb, 256);
            if (sb.ToString() == "IPWatchWnd") { found = h; return false; }
            return true;
        }, IntPtr.Zero);
        return found;
    }
    // 返回 -1 表示超时（窗口无响应），否则返回往返毫秒数
    public static long Ping(IntPtr h, uint timeout) {
        IntPtr r = IntPtr.Zero;
        var sw = System.Diagnostics.Stopwatch.StartNew();
        var ok = SendMessageTimeout(h, 0, IntPtr.Zero, IntPtr.Zero, 2, timeout, out r);
        sw.Stop();
        return ok == IntPtr.Zero ? -1 : sw.ElapsedMilliseconds;
    }
}
"@

Get-Process IPWatch -ErrorAction SilentlyContinue | Stop-Process -Force
Start-Sleep -Milliseconds 400

$home_ = Join-Path $env:TEMP ("ipwatch-smoke-" + [guid]::NewGuid().ToString("N").Substring(0, 6))
New-Item -ItemType Directory -Path $home_ | Out-Null
$env:IPWATCH_HOME = $home_
$proc = Start-Process -FilePath $exe -PassThru
Start-Sleep -Seconds 3

$hung = 0
$samples = 0
$max = 0
$t0 = Get-Date
while (((Get-Date) - $t0).TotalSeconds -lt $Seconds) {
    $h = [IPWatchProbe]::Find()
    if ($h -eq [IntPtr]::Zero) { Write-Host "x 窗口消失" -ForegroundColor Red; break }
    $ms = [IPWatchProbe]::Ping($h, 800)
    $samples++
    if ($ms -lt 0) { $hung++ } elseif ($ms -gt $max) { $max = $ms }
    Start-Sleep -Milliseconds 700
}

Write-Host ("探活 {0} 次，超时 {1} 次，最大延迟 {2} ms" -f $samples, $hung, $max)
if ($hung -gt 0) { Write-Host "x 出现无响应（假死）" -ForegroundColor Red }

$h = [IPWatchProbe]::Find()
[void][IPWatchProbe]::PostMessage($h, 0x0010, [IntPtr]::Zero, [IntPtr]::Zero)   # WM_CLOSE → 弹出关闭询问
Start-Sleep -Milliseconds 800
$closeOk = ([IPWatchProbe]::Ping($h, 800)) -ge 0
Write-Host ("关闭询问弹层后仍响应：{0}" -f $closeOk)

[void][IPWatchProbe]::PostMessage($h, 0x0111, [IntPtr]::new(4), [IntPtr]::Zero)  # 托盘菜单「退出」
Start-Sleep -Seconds 2
$gone = -not [bool](Get-Process -Id $proc.Id -ErrorAction SilentlyContinue)
Write-Host ("退出命令后进程已结束：{0}" -f $gone)

Remove-Item Env:IPWATCH_HOME -ErrorAction SilentlyContinue
Remove-Item $home_ -Recurse -Force -ErrorAction SilentlyContinue

if ($hung -eq 0 -and $closeOk -and $gone) {
    Write-Host "OK 冒烟测试通过" -ForegroundColor Green
} else {
    Write-Host "x 冒烟测试未通过" -ForegroundColor Red
    exit 1
}
