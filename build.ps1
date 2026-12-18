# 构建 IPWatch.exe
#
#   .\build.ps1              直接编译（用仓库里已提交的图标/版本资源 rsrc_windows_amd64.syso）
#   .\build.ps1 -Resources   先用 go-winres 重新生成资源再编译
#                            （需要先 go install github.com/tc-hib/go-winres@latest）
#   .\build.ps1 -Debug       编一个带控制台的调试版 dbg.exe，panic 和日志能看到

param(
    [switch]$Resources,
    [switch]$Debug
)

$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

if ($Resources) {
    if (-not (Get-Command go-winres -ErrorAction SilentlyContinue)) {
        throw "没找到 go-winres，先执行：go install github.com/tc-hib/go-winres@latest"
    }
    Write-Host "重新生成图标 / 版本资源 ..."
    go-winres simply --icon assets/ipwatch.ico --manifest gui --arch amd64 --out rsrc `
        --file-description "IPWatch - public IPv4 usage guard" `
        --product-version 1.0.0.0 --file-version 1.0.0.0
    Copy-Item "rsrc/rsrc_windows_amd64.syso" "." -Force
}

if ($Debug) {
    Write-Host "构建调试版 dbg.exe ..."
    go build -o dbg.exe .
    if ($LASTEXITCODE -ne 0) { throw "构建失败" }
    $size = [math]::Round((Get-Item dbg.exe).Length / 1MB, 2)
    Write-Host "完成：dbg.exe  $size MB（控制台可见）"
    return
}

Write-Host "构建 IPWatch.exe ..."
go build -ldflags "-H=windowsgui -s -w" -o IPWatch.exe .
if ($LASTEXITCODE -ne 0) { throw "构建失败" }

$size = [math]::Round((Get-Item IPWatch.exe).Length / 1MB, 2)
Write-Host "完成：IPWatch.exe  $size MB"
